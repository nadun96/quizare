package tutorial

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/eval"
	"github.com/nadun96/quizplatform/internal/grading"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/quiz"
	"github.com/nadun96/quizplatform/internal/settings"
)

// A student's run through a tutorial (TU-FR-20 to TU-FR-34). Answers are
// checked page by page and marked as quiz answers are; written answers the
// teacher marks wait as pending. When marks and feedback show follows the
// tutorial's setting: once a page is checked, at the end, or on release.

var (
	errNotOpen     = httpx.NewError(http.StatusForbidden, "tutorial_not_open", "this tutorial isn't open yet")
	errForwardOnly = httpx.NewError(http.StatusConflict, "forward_only", "this tutorial goes forward only")
	errCheckpoint  = httpx.NewError(http.StatusConflict, "checkpoint", "finish this page first")
	errLocked      = httpx.NewError(http.StatusConflict, "answer_locked", "this answer has been checked and can't be changed")
	errFinished    = httpx.NewError(http.StatusConflict, "tutorial_finished", "you've finished this tutorial")
	errPastDue     = httpx.NewError(http.StatusConflict, "tutorial_past_due", "this tutorial is past its due date: you can read it, but not answer")
	errNotHere     = httpx.NewError(http.StatusConflict, "not_this_page", "answer the page you're on")
	errNoTriesLeft = httpx.NewError(http.StatusConflict, "no_tries_left", "no tries left")
	errNotFinished = httpx.NewError(http.StatusConflict, "not_finished", "finish this try first")
	errPageLocked  = httpx.NewError(http.StatusConflict, "page_locked", "this page is locked because you left the app too often: ask your teacher to unlock it")
)

type answer struct {
	Response   quiz.Response
	Score      float64
	Max        float64
	Correct    bool
	Status     string
	Tries      int
	Comment    string
	Method     string // key, llm or manual
	AIFeedback string
	AIMarked   bool
	Flagged    bool
	FlagReason string
	AnsweredAt time.Time
}

// visit is a student's time on a page and the times they left the app from it.
type visit struct {
	Seconds  int
	Leaves   int // where recorded or not allowed
	Allowed  int // where allowed, or through the page's links
	Away     int // seconds away, in all
	Forgiven int // leaves before the teacher last unlocked it
	LockedAt *time.Time
}

// run is everything a student's view is built from.
type run struct {
	t        Tutorial
	id       string
	try      int // which try this run is (D-206)
	current  int
	reached  int
	finished *time.Time
	pages    []Page
	qs       map[string]quiz.Question
	effs     map[string]settings.Effective
	answers  map[string]answer
	visits   map[string]visit // by page id
	review   grading.Review   // once finished: what the teacher lets them see (D-140)
}

// isLocked: the page is locked for leaving the app too often.
func (r *run) isLocked(p Page) bool { return r.visits[p.ID].LockedAt != nil }

func (r *run) pastDue(now time.Time) bool { return r.t.DueAt != nil && now.After(*r.t.DueAt) }

// readOnly: nothing more can be answered, so every page can be read.
func (r *run) readOnly(now time.Time) bool { return r.finished != nil || r.pastDue(now) }

// feedbackShown: marks and feedback for checked answers are visible.
func (r *run) feedbackShown() bool {
	switch r.t.Feedback {
	case FeedbackPage:
		return true
	case FeedbackEnd:
		return r.finished != nil
	}
	return r.t.ReleasedAt != nil
}

// canRetry: a checked answer may be tried again (a correct-answer checkpoint
// with tries left, its feedback showing it's wrong).
func (r *run) canRetry(p Page, a answer) bool {
	return p.Checkpoint == CheckCorrect && a.Status == "marked" && !a.Correct && (p.MaxTries == 0 || a.Tries < p.MaxTries)
}

// locked: an answer that can't change any more.
func (r *run) locked(p Page, qid string) bool {
	a, ok := r.answers[qid]
	if !ok {
		return false
	}
	if r.t.Feedback == FeedbackPage || r.t.LockAnswers {
		return !r.canRetry(p, a)
	}
	return false
}

// passed: the page's checkpoint lets the student go on.
func (r *run) passed(p Page) bool {
	for _, qid := range p.QuestionIDs {
		if _, ok := r.qs[qid]; !ok {
			continue // deleted since
		}
		a, ok := r.answers[qid]
		switch p.Checkpoint {
		case CheckAnswered:
			if !ok {
				return false
			}
		case CheckCorrect:
			// Answers the teacher marks can't be checked now: answering them is enough.
			if !ok || (a.Status == "marked" && !a.Correct && r.canRetry(p, a)) {
				return false
			}
		}
	}
	return true
}

func (s *Service) loadRun(ctx context.Context, t Tutorial, userID string, start bool) (*run, error) {
	r := &run{t: t}
	err := s.pool.QueryRow(ctx, `SELECT id, try, current, reached, finished_at FROM tutorial.runs WHERE tutorial_id=$1 AND user_id=$2 AND superseded_at IS NULL`, t.ID, userID).
		Scan(&r.id, &r.try, &r.current, &r.reached, &r.finished)
	if errors.Is(err, pgx.ErrNoRows) && start {
		err = s.pool.QueryRow(ctx, `INSERT INTO tutorial.runs(tutorial_id, user_id) VALUES ($1,$2)
			ON CONFLICT (tutorial_id, user_id) WHERE superseded_at IS NULL DO UPDATE SET updated_at=now() RETURNING id, try, current, reached, finished_at`, t.ID, userID).
			Scan(&r.id, &r.try, &r.current, &r.reached, &r.finished)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if r.pages, err = s.pages(ctx, t.ID); err != nil {
		return nil, err
	}
	qs, effs, err := s.questions.TutorialQuestions(ctx, t.QuizID)
	if err != nil {
		return nil, err
	}
	if r.finished != nil && s.access != nil {
		a, err := s.access(ctx, "tutorial", t.ID, userID)
		if err != nil {
			return nil, err
		}
		since := r.finished
		if t.Feedback == FeedbackRelease {
			since = t.ReleasedAt
			if since != nil && r.finished.After(*since) {
				since = r.finished
			}
		}
		r.review = a.At(since, s.now())
	}
	r.qs, r.effs = map[string]quiz.Question{}, effs
	for _, q := range qs {
		r.qs[q.ID] = q
	}
	r.answers = map[string]answer{}
	rows, err := s.pool.Query(ctx, `SELECT question_id, response, score, max_score, correct, status, tries, comment, method, ai_feedback, ai_marked, flagged, flag_reason, answered_at
		FROM tutorial.answers WHERE run_id=$1`, r.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var qid string
		var raw []byte
		var a answer
		if err := rows.Scan(&qid, &raw, &a.Score, &a.Max, &a.Correct, &a.Status, &a.Tries, &a.Comment, &a.Method, &a.AIFeedback, &a.AIMarked,
			&a.Flagged, &a.FlagReason, &a.AnsweredAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &a.Response)
		r.answers[qid] = a
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	// Pages may have been removed since: stay within the tutorial.
	if n := len(r.pages); n > 0 {
		r.current = min(r.current, n-1)
		r.reached = min(max(r.reached, r.current), n-1)
	}
	return r, s.loadVisits(ctx, r)
}

func (s *Service) loadVisits(ctx context.Context, r *run) error {
	r.visits = map[string]visit{}
	rows, err := s.pool.Query(ctx, `SELECT page_id, seconds, leaves, allowed_leaves, away_seconds, forgiven, locked_at FROM tutorial.visits WHERE run_id=$1`, r.id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid string
		var v visit
		if err := rows.Scan(&pid, &v.Seconds, &v.Leaves, &v.Allowed, &v.Away, &v.Forgiven, &v.LockedAt); err != nil {
			return err
		}
		r.visits[pid] = v
	}
	return rows.Err()
}

// arrive records that a student has opened the page they're on, so the
// teacher sees who reached it.
func (s *Service) arrive(ctx context.Context, r *run) error {
	if len(r.pages) == 0 || r.readOnly(s.now()) {
		return nil
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO tutorial.visits(run_id, page_id, first_at, last_at) VALUES ($1,$2,$3,$3)
		ON CONFLICT (run_id, page_id) DO UPDATE SET last_at=$3`, r.id, r.pages[r.current].ID, s.now())
	return err
}

// student finds a published tutorial a student may open: they're actively
// enrolled in its classroom, and it's open.
func (s *Service) student(ctx context.Context, userID, id string) (Tutorial, error) {
	t, err := scanTutorial(s.pool.QueryRow(ctx, `SELECT `+tutorialCols+` FROM tutorial.tutorials t WHERE t.id=$1 AND t.status='published'`, id))
	if err != nil {
		return t, err
	}
	tc, err := s.topics.TopicContext(ctx, "", t.TopicID)
	if err != nil {
		return t, err
	}
	e, ok, err := s.topics.GetEnrolment(ctx, tc.ClassroomID, userID)
	if err != nil {
		return t, err
	}
	if !ok || e.Status != "active" || tc.ClassroomArchived {
		return t, httpx.ErrNotFound
	}
	if t.OpensAt != nil && s.now().Before(*t.OpensAt) {
		return t, errNotOpen
	}
	return t, nil
}

// ---------- views ----------

// Mark is a checked answer's outcome, when feedback shows.
type Mark struct {
	Score    float64   `json:"score"`
	Max      float64   `json:"max"`
	Correct  bool      `json:"correct"`
	Pending  bool      `json:"pending"` // the teacher (or the AI) marks it
	Marking  bool      `json:"marking"` // the AI is marking it now
	Feedback string    `json:"feedback,omitempty"`
	Comment  string    `json:"comment,omitempty"`
	Key      *quiz.Key `json:"key,omitempty"` // the right answer, once theirs is final
}

// QuestionView is a question as the student sees it.
type QuestionView struct {
	quiz.StudentQuestion
	Response *quiz.Response `json:"response,omitempty"`
	Checked  bool           `json:"checked"`
	Locked   bool           `json:"locked"`
	Tries    int            `json:"tries"`
	Mark     *Mark          `json:"mark,omitempty"`
}

// PageView is one page as the student sees it.
type PageView struct {
	Index      int            `json:"index"`
	Title      string         `json:"title"`
	Blocks     []Block        `json:"blocks"`
	Questions  []QuestionView `json:"questions"`
	Checkpoint string         `json:"checkpoint"`
	MaxTries   int            `json:"max_tries"`
	Passed     bool           `json:"passed"` // the checkpoint lets them go on
	Leaving    string         `json:"leaving"`
	LockAfter  int            `json:"lock_after"`
	Leaves     int            `json:"leaves"` // counted toward the lock
	Locked     bool           `json:"locked"`
}

// PageSummary is a page in the tutorial's map.
type PageSummary struct {
	Title     string `json:"title"`
	Questions int    `json:"questions"`
	Done      bool   `json:"done"` // every question on it answered
	Open      bool   `json:"open"` // they may go there now
}

// Score is the tutorial's total, when it shows.
type Score struct {
	Score   float64 `json:"score"`
	Max     float64 `json:"max"`
	Pending int     `json:"pending"`
}

// RunView is a student's state in a tutorial.
type RunView struct {
	Tutorial struct {
		ID          string     `json:"id"`
		Title       string     `json:"title"`
		Description string     `json:"description"`
		AllowBack   bool       `json:"allow_back"`
		Feedback    string     `json:"feedback"`
		DueAt       *time.Time `json:"due_at,omitempty"`
		// The byline, for the newspaper-style reader (D-107).
		Teacher     string     `json:"teacher"`
		Classroom   string     `json:"classroom"`
		Topic       string     `json:"topic"`
		PublishedAt *time.Time `json:"published_at,omitempty"`
	} `json:"tutorial"`
	Current  int             `json:"current"`
	Reached  int             `json:"reached"`
	Finished bool            `json:"finished"`
	ReadOnly bool            `json:"read_only"`
	PastDue  bool            `json:"past_due"`
	Pages    []PageSummary   `json:"pages"`
	Page     *PageView       `json:"page,omitempty"`
	Score    *Score          `json:"score,omitempty"`
	Review   *grading.Review `json:"review,omitempty"` // D-140
	// Tries (D-206): this try, how many are allowed (0 = no limit), which
	// counts, and whether they may start again now.
	Try        int    `json:"try"`
	Tries      int    `json:"tries"`
	TriesCount string `json:"tries_count"`
	CanRetry   bool   `json:"can_retry"`
}

// retryProblem says why the student may not start again now, or nil.
func (r *run) retryProblem(now time.Time) error {
	switch {
	case r.finished == nil:
		return errNotFinished
	case r.pastDue(now):
		return errPastDue
	case r.t.Tries > 0 && r.try >= r.t.Tries:
		return errNoTriesLeft
	}
	return nil
}

func feedbackText(q quiz.Question, a answer) string {
	if a.Correct {
		return q.Feedback.Correct
	}
	return q.Feedback.Incorrect
}

func (s *Service) pageView(r *run, i int) *PageView {
	p := r.pages[i]
	vis := r.visits[p.ID]
	v := &PageView{Index: i, Title: p.Title, Blocks: p.Blocks, Checkpoint: p.Checkpoint, MaxTries: p.MaxTries, Passed: r.passed(p) && vis.LockedAt == nil,
		Leaving: p.Leaving, LockAfter: p.LockAfter, Leaves: vis.Leaves - vis.Forgiven, Locked: vis.LockedAt != nil, Questions: []QuestionView{}}
	if v.Blocks == nil {
		v.Blocks = []Block{}
	}
	shown := r.feedbackShown() && r.review.Detail != grading.DetailMarks
	ro := r.readOnly(s.now())
	for _, qid := range p.QuestionIDs {
		q, ok := r.qs[qid]
		if !ok {
			continue
		}
		qv := QuestionView{StudentQuestion: q.Mixed(r.id), Locked: ro || r.locked(p, qid) || v.Locked}
		if a, ok := r.answers[qid]; ok {
			resp := a.Response
			qv.Response, qv.Checked, qv.Tries = &resp, true, a.Tries
			if shown {
				m := &Mark{Score: a.Score, Max: a.Max, Correct: a.Correct, Pending: a.Status == "pending", Comment: a.Comment,
					Marking: a.Status == "pending" && a.Method == "llm" && !a.Flagged}
				if a.Status == "marked" {
					m.Feedback = a.AIFeedback
					if m.Feedback == "" {
						m.Feedback = feedbackText(q, a)
					}
				}
				// The right answer, once theirs can't change.
				if (qv.Locked || ro) && q.Type.KeyAllowed() && r.review.Detail != grading.DetailCorrectness {
					k := q.Key.Public() // never the rubric
					m.Key = &k
				}
				qv.Mark = m
			}
		}
		v.Questions = append(v.Questions, qv)
	}
	return v
}

// mayOpen: page i can be shown now.
func (r *run) mayOpen(i int, now time.Time) bool {
	switch {
	case i < 0 || i >= len(r.pages):
		return false
	case r.readOnly(now):
		return true
	case i > r.reached:
		return false
	case i < r.current && !r.t.AllowBack:
		return false
	}
	return true
}

func (s *Service) view(r *run, page int) RunView {
	var v RunView
	v.Tutorial.ID, v.Tutorial.Title, v.Tutorial.Description = r.t.ID, r.t.Title, r.t.Description
	v.Tutorial.AllowBack, v.Tutorial.Feedback, v.Tutorial.DueAt = r.t.AllowBack, r.t.Feedback, r.t.DueAt
	now := s.now()
	v.Current, v.Reached, v.Finished, v.ReadOnly, v.PastDue = r.current, r.reached, r.finished != nil, r.readOnly(now), r.pastDue(now)
	v.Try, v.Tries, v.TriesCount, v.CanRetry = r.try, r.t.Tries, r.t.TriesCount, r.retryProblem(now) == nil
	v.Pages = make([]PageSummary, len(r.pages))
	for i, p := range r.pages {
		done := true
		n := 0
		for _, qid := range p.QuestionIDs {
			if _, ok := r.qs[qid]; !ok {
				continue
			}
			n++
			if _, ok := r.answers[qid]; !ok {
				done = false
			}
		}
		v.Pages[i] = PageSummary{Title: p.Title, Questions: n, Done: done, Open: r.mayOpen(i, now)}
	}
	if len(r.pages) > 0 {
		if !r.mayOpen(page, now) {
			page = r.current
		}
		v.Page = s.pageView(r, page)
	}
	if r.finished != nil && (r.review.Detail != "" || r.review.Until != nil) {
		rv := r.review
		v.Review = &rv
	}
	if r.feedbackShown() {
		sc := &Score{}
		for _, p := range r.pages {
			for _, qid := range p.QuestionIDs {
				q, ok := r.qs[qid]
				if !ok {
					continue
				}
				sc.Max += q.Marks
				if a, ok := r.answers[qid]; ok {
					if a.Status == "pending" {
						sc.Pending++
					} else {
						sc.Score += a.Score
					}
				}
			}
		}
		v.Score = sc
	}
	return v
}

// ---------- the student's actions ----------

// Open starts or resumes a run and shows the page they're on.
func (s *Service) Open(ctx context.Context, userID, id string) (RunView, error) {
	t, err := s.student(ctx, userID, id)
	if err != nil {
		return RunView{}, err
	}
	r, err := s.loadRun(ctx, t, userID, true)
	if err != nil {
		return RunView{}, err
	}
	if err := s.arrive(ctx, r); err != nil {
		return RunView{}, err
	}
	return s.view(r, r.current), nil
}

// Page shows one page, if they may see it.
func (s *Service) Page(ctx context.Context, userID, id string, i int) (RunView, error) {
	t, err := s.student(ctx, userID, id)
	if err != nil {
		return RunView{}, err
	}
	r, err := s.loadRun(ctx, t, userID, true)
	if err != nil {
		return RunView{}, err
	}
	if !r.mayOpen(i, s.now()) {
		return RunView{}, httpx.ErrNotFound
	}
	return s.view(r, i), nil
}

// Go moves to another page: back, if the tutorial allows it, or on, once
// every page before it is passed.
func (s *Service) Go(ctx context.Context, userID, id string, to int) (RunView, error) {
	t, err := s.student(ctx, userID, id)
	if err != nil {
		return RunView{}, err
	}
	r, err := s.loadRun(ctx, t, userID, true)
	if err != nil {
		return RunView{}, err
	}
	now := s.now()
	switch {
	case to < 0 || to >= len(r.pages):
		return RunView{}, httpx.ErrNotFound
	case r.readOnly(now):
		return s.view(r, to), nil // reading only: nothing to record
	case to < r.current && !t.AllowBack:
		return RunView{}, errForwardOnly
	case to > r.current && r.isLocked(r.pages[r.current]):
		return RunView{}, errPageLocked
	}
	for i := r.current; i < to; i++ {
		if !r.passed(r.pages[i]) {
			return RunView{}, errCheckpoint
		}
	}
	r.current = to
	r.reached = max(r.reached, to)
	if _, err := s.pool.Exec(ctx, `UPDATE tutorial.runs SET current=$2, reached=$3, updated_at=now() WHERE id=$1`, r.id, r.current, r.reached); err != nil {
		return RunView{}, err
	}
	if err := s.arrive(ctx, r); err != nil {
		return RunView{}, err
	}
	return s.view(r, to), nil
}

// AnswerInput is a page's answers to check, by question id.
type AnswerInput struct {
	Page      int                      `json:"page"`
	Responses map[string]quiz.Response `json:"responses"`
}

// Answer checks answers on the page they're on, and marks them.
func (s *Service) Answer(ctx context.Context, userID, id string, in AnswerInput) (RunView, error) {
	t, err := s.student(ctx, userID, id)
	if err != nil {
		return RunView{}, err
	}
	r, err := s.loadRun(ctx, t, userID, true)
	if err != nil {
		return RunView{}, err
	}
	now := s.now()
	switch {
	case r.finished != nil:
		return RunView{}, errFinished
	case r.pastDue(now):
		return RunView{}, errPastDue
	case in.Page != r.current || in.Page < 0 || in.Page >= len(r.pages):
		return RunView{}, errNotHere
	case len(in.Responses) == 0:
		return RunView{}, httpx.Invalid(map[string]string{"responses": "answer at least one question"})
	case r.isLocked(r.pages[in.Page]):
		return RunView{}, errPageLocked
	}
	p := r.pages[in.Page]
	onPage := map[string]bool{}
	for _, qid := range p.QuestionIDs {
		onPage[qid] = true
	}
	f := map[string]string{}
	for qid, resp := range in.Responses {
		q, ok := r.qs[qid]
		switch {
		case !ok || !onPage[qid]:
			f[qid] = "not a question on this page"
		case r.locked(p, qid):
			return RunView{}, errLocked
		default:
			if err := quiz.ValidateResponse(q, resp); err != nil {
				f[qid] = err.Error()
			} else if !eval.Answered(&resp) {
				f[qid] = "answer the question"
			}
		}
	}
	if len(f) > 0 {
		return RunView{}, httpx.Invalid(f)
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for qid, resp := range in.Responses {
			q, eff := r.qs[qid], r.effs[qid]
			a := answer{Response: resp, Max: q.Marks, Status: "marked", Tries: r.answers[qid].Tries + 1, AnsweredAt: now}
			switch a.Method = eval.Method(q, eff.EvaluationMethod); a.Method {
			case "key":
				res := eval.MarkByKey(q, &resp)
				a.Score, a.Correct = res.Score, res.Correct
			case "llm":
				// The teacher's AI marks it (D-75); without a usable key, the teacher does.
				a.Status, a.Method = "pending", "manual"
				if s.llm != nil {
					ok, err := s.llm.EnqueueTutorialTx(ctx, tx, LLMRequest{TeacherID: r.t.TeacherID, RunID: r.id, QuestionID: qid, KeyID: eff.LLMKeyID, Model: eff.LLMModel})
					if err != nil {
						return err
					}
					if ok {
						a.Method = "llm"
					}
				}
			default:
				a.Status = "pending"
			}
			raw, _ := json.Marshal(resp)
			if _, err := tx.Exec(ctx, `INSERT INTO tutorial.answers(run_id, question_id, response, score, max_score, correct, status, tries, answered_at, method)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
				ON CONFLICT (run_id, question_id) DO UPDATE SET response=EXCLUDED.response, score=EXCLUDED.score, max_score=EXCLUDED.max_score,
					correct=EXCLUDED.correct, status=EXCLUDED.status, tries=EXCLUDED.tries, comment='', answered_at=EXCLUDED.answered_at,
					method=EXCLUDED.method, ai_feedback='', ai_marked=false, flagged=false, flag_reason=''`,
				r.id, qid, raw, a.Score, a.Max, a.Correct, a.Status, a.Tries, now, a.Method); err != nil {
				return err
			}
			r.answers[qid] = a
		}
		_, err := tx.Exec(ctx, `UPDATE tutorial.runs SET updated_at=now() WHERE id=$1`, r.id)
		return err
	})
	if err != nil {
		return RunView{}, err
	}
	return s.view(r, in.Page), nil
}

// Finish ends the run, from the last page once it's passed.
func (s *Service) Finish(ctx context.Context, userID, id string) (RunView, error) {
	t, err := s.student(ctx, userID, id)
	if err != nil {
		return RunView{}, err
	}
	r, err := s.loadRun(ctx, t, userID, true)
	if err != nil {
		return RunView{}, err
	}
	if r.finished != nil {
		return s.view(r, r.current), nil
	}
	last := len(r.pages) - 1
	if last < 0 || r.current != last {
		return RunView{}, httpx.NewError(http.StatusConflict, "not_last_page", "go to the last page to finish")
	}
	if r.isLocked(r.pages[last]) && !r.pastDue(s.now()) {
		return RunView{}, errPageLocked
	}
	if !r.passed(r.pages[last]) && !r.pastDue(s.now()) {
		return RunView{}, errCheckpoint
	}
	now := s.now()
	if _, err := s.pool.Exec(ctx, `UPDATE tutorial.runs SET finished_at=$2, updated_at=$2 WHERE id=$1`, r.id, now); err != nil {
		return RunView{}, err
	}
	r.finished = &now
	return s.view(r, r.current), nil
}

// Retry starts a new try after a finished one, while tries are left and it
// isn't past due (D-206). The old run and its answers are kept.
func (s *Service) Retry(ctx context.Context, userID, id string) (RunView, error) {
	t, err := s.student(ctx, userID, id)
	if err != nil {
		return RunView{}, err
	}
	r, err := s.loadRun(ctx, t, userID, false)
	if err != nil {
		return RunView{}, err
	}
	if err := r.retryProblem(s.now()); err != nil {
		return RunView{}, err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE tutorial.runs SET superseded_at=now() WHERE id=$1 AND superseded_at IS NULL`, r.id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNotFinished // someone else started it already
		}
		_, err = tx.Exec(ctx, `INSERT INTO tutorial.runs(tutorial_id, user_id, try) VALUES ($1,$2,$3)`, t.ID, userID, r.try+1)
		return err
	})
	if err != nil {
		return RunView{}, err
	}
	return s.Open(ctx, userID, id)
}

// MyTutorial is a published tutorial in a student's list.
type MyTutorial struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Classroom   string     `json:"classroom"`
	Pages       int        `json:"page_count"`
	DueAt       *time.Time `json:"due_at,omitempty"`
	OpensAt     *time.Time `json:"opens_at,omitempty"`
	Started     bool       `json:"started"`
	Reached     int        `json:"reached"`
	Finished    bool       `json:"finished"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
}

// Mine lists the published tutorials of the classrooms a student is in.
func (s *Service) Mine(ctx context.Context, userID string) ([]MyTutorial, error) {
	rows, err := s.pool.Query(ctx, `SELECT t.id, t.title, c.name, (SELECT count(*) FROM tutorial.pages p WHERE p.tutorial_id=t.id), t.due_at, t.opens_at,
			r.id IS NOT NULL, coalesce(r.reached, 0), r.finished_at IS NOT NULL, t.published_at
		FROM tutorial.tutorials t
		JOIN content.topics tp ON tp.id = t.topic_id
		JOIN content.modules m ON m.id = tp.module_id
		JOIN content.classrooms c ON c.id = m.classroom_id AND c.archived_at IS NULL
		JOIN content.enrolments e ON e.classroom_id = c.id AND e.user_id = $1 AND e.status = 'active'
		LEFT JOIN tutorial.runs r ON r.tutorial_id = t.id AND r.user_id = $1 AND r.superseded_at IS NULL
		WHERE t.status = 'published'
		ORDER BY (r.finished_at IS NOT NULL), t.due_at NULLS LAST, t.published_at DESC LIMIT 200`, userID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (MyTutorial, error) {
		var m MyTutorial
		return m, r.Scan(&m.ID, &m.Title, &m.Classroom, &m.Pages, &m.DueAt, &m.OpensAt, &m.Started, &m.Reached, &m.Finished, &m.PublishedAt)
	})
	if out == nil {
		out = []MyTutorial{}
	}
	return out, err
}

// withByline adds who wrote the tutorial and where it sits, for the reader's
// masthead (D-107). A view that failed passes through untouched.
func (s *Service) withByline(ctx context.Context) func(RunView, error) (RunView, error) {
	return func(v RunView, err error) (RunView, error) {
		if err != nil || v.Tutorial.ID == "" {
			return v, err
		}
		_ = s.pool.QueryRow(ctx, `SELECT coalesce(u.name, ''), c.name, tp.name, t.published_at FROM tutorial.tutorials t
			JOIN content.topics tp ON tp.id = t.topic_id JOIN content.modules m ON m.id = tp.module_id
			JOIN content.classrooms c ON c.id = m.classroom_id LEFT JOIN auth.users u ON u.id = t.teacher_id
			WHERE t.id = $1`, v.Tutorial.ID).Scan(&v.Tutorial.Teacher, &v.Tutorial.Classroom, &v.Tutorial.Topic, &v.Tutorial.PublishedAt)
		return v, nil
	}
}

// RunWork is a run's questions and answers, for a classmate's peer review
// (D-207): the questions on its pages, without their keys, page by page.
func (s *Service) RunWork(ctx context.Context, runID string) ([]grading.PeerAnswer, error) {
	var quizID, tutorialID string
	if err := s.pool.QueryRow(ctx, `SELECT t.quiz_id::text, t.id::text FROM tutorial.runs r JOIN tutorial.tutorials t ON t.id = r.tutorial_id WHERE r.id = $1`, runID).Scan(&quizID, &tutorialID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.ErrNotFound
		}
		return nil, err
	}
	qs, _, err := s.questions.TutorialQuestions(ctx, quizID)
	if err != nil {
		return nil, err
	}
	answers := map[string]*quiz.Response{}
	rows, err := s.pool.Query(ctx, `SELECT question_id::text, response FROM tutorial.answers WHERE run_id = $1`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var r quiz.Response
		if json.Unmarshal(raw, &r) == nil {
			answers[id] = &r
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	byID := map[string]quiz.Question{}
	for _, q := range qs {
		byID[q.ID] = q
	}
	pages, err := s.pages(ctx, tutorialID)
	if err != nil {
		return nil, err
	}
	out := []grading.PeerAnswer{}
	for _, p := range pages {
		for _, id := range p.QuestionIDs {
			if q, ok := byID[id]; ok {
				out = append(out, grading.PeerAnswer{QuestionID: id, Question: q.StudentView(), Response: answers[id]})
			}
		}
	}
	return out, nil
}
