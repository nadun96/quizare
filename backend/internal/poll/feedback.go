package poll

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// AI feedback on poll answers as they come in (D-182). The teacher turns it on
// for a question; each answer then waits in a queue for the teacher's AI key,
// and the participant sees their own feedback a moment later. An answer
// changed while it waits is judged once, as it ended up.

const (
	// feedbackDelay lets someone finish typing before the AI reads the answer.
	feedbackDelay = 3 * time.Second
	// feedbackPerQuestion caps how often one participant's answers go to the
	// AI, times the questions that ask for feedback: the key costs money.
	feedbackPerQuestion = 10
)

// FeedbackJob names one answer for the LLM gateway.
type FeedbackJob struct {
	TeacherID string `json:"teacher_id"`
	Job       string `json:"job"`
}

// FeedbackQueue schedules AI feedback in the caller's transaction. ok=false
// means the teacher has no usable key.
type FeedbackQueue interface {
	EnqueuePollTx(ctx context.Context, tx pgx.Tx, job FeedbackJob, delay time.Duration) (ok bool, err error)
	HasKey(ctx context.Context, teacherID string) (bool, error)
}

func (s *Service) SetFeedback(q FeedbackQueue) { s.ai = q }

// Feedback is what a participant sees of the AI's feedback on their answer.
type Feedback struct {
	// Status: pending, done, failed, or held until the right answer is shown,
	// because feedback would give it away.
	Status string `json:"status"`
	Text   string `json:"text,omitempty"`
	Ahead  int    `json:"ahead,omitempty"` // answers before this one in the poll's queue
}

var errNoFeedback = errors.New("no feedback for this answer")

// queueFeedback puts an answer in the queue. It reports whether the answer is
// waiting. force asks again about an answer that already has its feedback.
func (s *Service) queueFeedback(ctx context.Context, p *Poll, q Question, pid string, force bool) (bool, error) {
	if s.ai == nil || !q.AI.Asked() {
		return false, nil
	}
	limit := 0
	if err := s.pool.QueryRow(ctx, `SELECT count(*) * $2::int FROM poll.questions WHERE poll_id=$1 AND ai IS NOT NULL`, p.ID, feedbackPerQuestion).Scan(&limit); err != nil {
		return false, err
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var job string
		err := tx.QueryRow(ctx, `INSERT INTO poll.feedback AS f (participant_id, question_id, poll_id, value)
			SELECT participant_id, question_id, poll_id, value FROM poll.responses WHERE participant_id=$1 AND question_id=$2
			ON CONFLICT (participant_id, question_id) DO UPDATE SET job=gen_random_uuid(), value=EXCLUDED.value, status='pending', text='', error='',
				queued_at=clock_timestamp(), done_at=NULL
			WHERE $3 OR f.status='failed' OR f.value IS DISTINCT FROM EXCLUDED.value
			RETURNING job::text`, pid, q.ID, force).Scan(&job)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // the same answer again: its feedback stands
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE poll.participants SET ai_calls=ai_calls+1 WHERE id=$1 AND ($3 OR ai_calls < $2)`, pid, limit, force)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errNoFeedback
		}
		ok, err := s.ai.EnqueuePollTx(ctx, tx, FeedbackJob{TeacherID: p.TeacherID, Job: job}, feedbackDelay)
		if err == nil && !ok {
			err = errNoFeedback
		}
		return err
	})
	if errors.Is(err, errNoFeedback) {
		// What was said about an earlier answer doesn't fit this one.
		_, err = s.pool.Exec(ctx, `DELETE FROM poll.feedback f USING poll.responses r
			WHERE f.participant_id=$1 AND f.question_id=$2 AND r.participant_id=$1 AND r.question_id=$2 AND f.value IS DISTINCT FROM r.value`, pid, q.ID)
		return false, err
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// feedbackOf is a participant's feedback, by question.
func (s *Service) feedbackOf(ctx context.Context, p *Poll, pid string) (map[string]Feedback, error) {
	asked := map[string]Question{}
	for _, q := range p.Questions {
		if q.AI.Asked() {
			asked[q.ID] = q
		}
	}
	if len(asked) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT f.question_id::text, f.status, f.text,
			CASE WHEN f.status='pending' THEN (SELECT count(*) FROM poll.feedback x WHERE x.poll_id=f.poll_id AND x.status='pending' AND x.queued_at < f.queued_at) ELSE 0 END
		FROM poll.feedback f WHERE f.participant_id=$1`, pid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Feedback{}
	for rows.Next() {
		var id string
		var f Feedback
		if err := rows.Scan(&id, &f.Status, &f.Text, &f.Ahead); err != nil {
			return nil, err
		}
		q, ok := asked[id]
		if !ok {
			continue // turned off since
		}
		if f.Status == "done" && p.Scoring && q.Key != nil && !p.answersVisible(q, true, false) {
			f = Feedback{Status: "held"}
		}
		out[id] = f
	}
	return out, rows.Err()
}

// MyFeedback is the caller's feedback, for a page waiting for it.
func (s *Service) MyFeedback(ctx context.Context, code string, c Caller) (map[string]Feedback, error) {
	p, err := s.pollByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if p.Questions, err = s.questions(ctx, p.ID); err != nil {
		return nil, err
	}
	pid, _, err := s.findParticipant(ctx, p, c)
	if err != nil || pid == "" {
		return map[string]Feedback{}, err
	}
	out, err := s.feedbackOf(ctx, p, pid)
	if out == nil {
		out = map[string]Feedback{}
	}
	return out, err
}

// ---------- for the LLM gateway ----------

// FeedbackItem is the answer the AI gives feedback on, in words.
type FeedbackItem struct {
	TeacherID string
	Who       string // the participant's id, to make a pseudonym of
	Question  Question
	Answer    string
	Right     string // the right answer, when the question has one
}

// FeedbackItem returns an answer still waiting, or ErrNotFound when it was
// changed, cleared or given feedback since.
func (s *Service) FeedbackItem(ctx context.Context, job string) (FeedbackItem, error) {
	var it FeedbackItem
	var qid string
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT p.teacher_id::text, f.participant_id::text, f.question_id::text, f.value
		FROM poll.feedback f JOIN poll.polls p ON p.id=f.poll_id WHERE f.job=$1 AND f.status='pending'`, job).Scan(&it.TeacherID, &it.Who, &qid, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return it, httpx.ErrNotFound
	}
	if err != nil {
		return it, err
	}
	var a Answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return it, err
	}
	if it.Question, err = scanQuestion(s.pool.QueryRow(ctx, `SELECT `+questionCols+` FROM poll.questions WHERE id=$1`, qid)); err != nil {
		return it, err
	}
	if !it.Question.AI.Asked() { // turned off while it waited
		_, err := s.pool.Exec(ctx, `DELETE FROM poll.feedback WHERE job=$1`, job)
		return it, errors.Join(httpx.ErrNotFound, err)
	}
	it.Answer, it.Right = it.Question.Describe(a), it.Question.DescribeKey()
	return it, nil
}

// ApplyFeedback stores the AI's feedback, unless the answer changed.
func (s *Service) ApplyFeedback(ctx context.Context, job, text string) error {
	_, err := s.pool.Exec(ctx, `UPDATE poll.feedback SET status='done', text=$2, done_at=now() WHERE job=$1 AND status='pending'`, job, strings.TrimSpace(text))
	return err
}

// FeedbackFailed says why there is none; the teacher sees the reason and can ask again.
func (s *Service) FeedbackFailed(ctx context.Context, job, reason string) error {
	_, err := s.pool.Exec(ctx, `UPDATE poll.feedback SET status='failed', error=$2, done_at=now() WHERE job=$1 AND status='pending'`, job, reason)
	return err
}

// ---------- the teacher's side ----------

// FeedbackCount is how far a question's queue is.
type FeedbackCount struct {
	Waiting int    `json:"waiting"`
	Done    int    `json:"done"`
	Failed  int    `json:"failed"`
	None    int    `json:"none"`            // answers nothing was asked about
	Error   string `json:"error,omitempty"` // the latest reason for a failure
}

// FeedbackState is the poll's feedback queue, for its teacher.
type FeedbackState struct {
	HasKey    bool                     `json:"has_key"`
	Questions map[string]FeedbackCount `json:"questions"` // the questions that ask for feedback
}

func (s *Service) FeedbackState(ctx context.Context, teacherID, pollID string) (FeedbackState, error) {
	st := FeedbackState{Questions: map[string]FeedbackCount{}}
	p, err := s.ownedPoll(ctx, teacherID, pollID)
	if err != nil {
		return st, err
	}
	if s.ai != nil {
		if st.HasKey, err = s.ai.HasKey(ctx, p.TeacherID); err != nil {
			return st, err
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT q.id::text,
			count(*) FILTER (WHERE f.status='pending'), count(*) FILTER (WHERE f.status='done'), count(*) FILTER (WHERE f.status='failed'),
			count(r.participant_id) FILTER (WHERE f.status IS NULL), coalesce((array_agg(f.error ORDER BY f.done_at DESC) FILTER (WHERE f.status='failed'))[1], '')
		FROM poll.questions q LEFT JOIN poll.responses r ON r.question_id=q.id
			LEFT JOIN poll.feedback f ON f.participant_id=r.participant_id AND f.question_id=r.question_id
		WHERE q.poll_id=$1 AND q.ai IS NOT NULL GROUP BY q.id`, p.ID)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var c FeedbackCount
		if err := rows.Scan(&id, &c.Waiting, &c.Done, &c.Failed, &c.None, &c.Error); err != nil {
			return st, err
		}
		st.Questions[id] = c
	}
	return st, rows.Err()
}

// AskFeedback queues the answers of one question that have no feedback, or all
// of them again (after changing what the AI is told).
func (s *Service) AskFeedback(ctx context.Context, teacherID, pollID, questionID string, again bool) (int, error) {
	p, err := s.ownedPoll(ctx, teacherID, pollID)
	if err != nil {
		return 0, err
	}
	q, err := s.ownedQuestion(ctx, teacherID, questionID)
	if err != nil {
		return 0, err
	}
	if q.PollID != p.ID {
		return 0, httpx.ErrNotFound
	}
	if !q.AI.Asked() {
		return 0, httpx.Conflict("turn on AI feedback for this question first")
	}
	if s.ai == nil {
		return 0, httpx.Conflict("AI feedback isn't available")
	}
	if ok, err := s.ai.HasKey(ctx, p.TeacherID); err != nil {
		return 0, err
	} else if !ok {
		return 0, httpx.Conflict("add an AI key in Settings first")
	}
	rows, err := s.pool.Query(ctx, `SELECT r.participant_id::text FROM poll.responses r
			LEFT JOIN poll.feedback f ON f.participant_id=r.participant_id AND f.question_id=r.question_id
		WHERE r.question_id=$1 AND (f.status IS NULL OR f.status='failed' OR ($2 AND f.status='done')) ORDER BY r.updated_at`, q.ID, again)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	n := 0
	for _, pid := range ids {
		ok, err := s.queueFeedback(ctx, p, q, pid, true)
		if err != nil {
			return n, err
		}
		if ok {
			n++
		}
	}
	return n, nil
}

func (s *Service) feedbackRoutes(r chi.Router) {
	r.Method("GET", "/polls/{id}/feedback", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		st, err := s.FeedbackState(r.Context(), teacherID(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, st)
		return nil
	}))
	r.Method("POST", "/polls/{id}/feedback", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			QuestionID string `json:"question_id"`
			Again      bool   `json:"again"` // also answers that have their feedback
		}
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		if in.QuestionID == "" {
			return httpx.Invalid(map[string]string{"question_id": "choose a question"})
		}
		n, err := s.AskFeedback(r.Context(), teacherID(r), chi.URLParam(r, "id"), in.QuestionID, in.Again)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]int{"queued": n})
		return nil
	}))
}

func (s *Service) hMyFeedback(w http.ResponseWriter, r *http.Request) error {
	out, err := s.MyFeedback(r.Context(), chi.URLParam(r, "code"), caller(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"feedback": out})
	return nil
}
