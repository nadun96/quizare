package dashboard

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// A student's view of one classroom they're enrolled in (D-138): what's on
// now, what's due, what's coming, and everything they've completed.

// FinishedQuiz is a quiz a student took, as the live module sees it: its
// release depends on the session's settings.
type FinishedQuiz struct {
	AttemptID string
	Title     string
	State     string // submitted or invalidated
	Released  bool
	At        *time.Time
}

// SetFinishedQuizzes gives the service a student's finished quizzes in a classroom.
func (s *Service) SetFinishedQuizzes(f func(ctx context.Context, userID, classroomID string) ([]FinishedQuiz, error)) {
	s.finished = f
}

// Done is something the student has completed.
type Done struct {
	Kind   string     `json:"kind"` // quiz, tutorial, presentation
	ID     string     `json:"id"`
	Title  string     `json:"title"`
	At     *time.Time `json:"at,omitempty"`
	Status string     `json:"status"` // submitted, invalidated, finished
	// The mark, once the student may see it.
	Released   bool     `json:"released"`
	Score      *float64 `json:"score,omitempty"`
	Max        *float64 `json:"max,omitempty"`
	Pct        *float64 `json:"pct,omitempty"`
	Passed     *bool    `json:"passed,omitempty"`
	Pending    bool     `json:"pending,omitempty"`     // still being marked
	Tries      int      `json:"tries,omitempty"`       // of a quiz, when more than one
	TriesCount string   `json:"tries_count,omitempty"` // average or latest; empty: the best try (D-204)
	Href       string   `json:"href,omitempty"`
	// Where it sits, for results by topic and module (D-185); empty outside them.
	TopicID  string `json:"topic_id,omitempty"`
	Topic    string `json:"topic,omitempty"`
	ModuleID string `json:"module_id,omitempty"`
	Module   string `json:"module,omitempty"`
}

// ClassroomWork is the whole view.
type ClassroomWork struct {
	ClassroomID   string  `json:"classroom_id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	Icon          string  `json:"icon"` // the classroom icon's version; empty: none (D-167)
	Teacher       string  `json:"teacher"`
	Status        string  `json:"status"` // active, or pending approval
	StudentNumber *string `json:"student_number"`
	Live          []Item  `json:"live"`
	Due           []Item  `json:"due"`      // overdue first, then by date, then undated
	Upcoming      []Item  `json:"upcoming"` // not open yet
	Completed     []Done  `json:"completed"`
}

// dueRank orders the to-do list: overdue and missed first, then what has a date.
func dueRank(it Item) int {
	switch it.Status {
	case "overdue":
		return 0
	case "missed":
		return 1
	case "due_soon":
		return 2
	case "due":
		return 3
	case "in_progress":
		return 4
	}
	return 5
}

// Classroom builds the view for a student enrolled in the classroom.
func (s *Service) Classroom(ctx context.Context, userID, classroomID string) (ClassroomWork, error) {
	w := ClassroomWork{ClassroomID: classroomID, Live: []Item{}, Due: []Item{}, Upcoming: []Item{}, Completed: []Done{}}
	err := s.pool.QueryRow(ctx, `SELECT c.name, c.description, coalesce(u.name, ''), e.status, e.student_number, coalesce(c.icon_version, '')
		FROM content.enrolments e JOIN content.classrooms c ON c.id = e.classroom_id AND c.archived_at IS NULL
		LEFT JOIN auth.users u ON u.id = c.teacher_id
		WHERE e.classroom_id::text = $1 AND e.user_id = $2 AND e.status IN ('active', 'pending')`, classroomID, userID).
		Scan(&w.Name, &w.Description, &w.Teacher, &w.Status, &w.StudentNumber, &w.Icon)
	if errors.Is(err, pgx.ErrNoRows) {
		return w, httpx.ErrNotFound
	}
	if err != nil {
		return w, err
	}
	if w.Status != "active" {
		return w, nil // nothing to do until the teacher approves them
	}

	lists := map[string][]Item{}
	if err := s.student(ctx, userID, classroomID, lists); err != nil {
		return w, err
	}
	if err := s.offline(ctx, userID, classroomID, &w); err != nil {
		return w, err
	}
	if err := s.groupWork(ctx, userID, classroomID, &w); err != nil { // D-177
		return w, err
	}
	w.Live = append(w.Live, lists[ListLive]...)
	w.Due = append(append(w.Due, lists[ListOverdue]...), lists[ListPending]...)
	for _, it := range lists[ListUpcoming] {
		if it.Status == "opens" {
			w.Upcoming = append(w.Upcoming, it)
		} else {
			w.Due = append(w.Due, it)
		}
	}
	sort.SliceStable(w.Due, func(i, j int) bool {
		a, b := w.Due[i], w.Due[j]
		if ra, rb := dueRank(a), dueRank(b); ra != rb {
			return ra < rb
		}
		return a.At != nil && b.At != nil && a.At.Before(*b.At)
	})
	sort.SliceStable(w.Upcoming, func(i, j int) bool {
		a, b := w.Upcoming[i].At, w.Upcoming[j].At
		return a != nil && b != nil && a.Before(*b)
	})

	if err := s.completedQuizzes(ctx, userID, classroomID, &w); err != nil {
		return w, err
	}
	if err := s.completedLessons(ctx, userID, classroomID, &w); err != nil {
		return w, err
	}
	if err := s.placeCompleted(ctx, userID, classroomID, &w); err != nil {
		return w, err
	}

	sort.SliceStable(w.Completed, func(i, j int) bool {
		a, b := w.Completed[i].At, w.Completed[j].At
		return a != nil && (b == nil || a.After(*b))
	})
	return w, nil
}

// placeCompleted says which topic and module each finished item is in (D-185).
func (s *Service) placeCompleted(ctx context.Context, userID, classroomID string, w *ClassroomWork) error {
	if len(w.Completed) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx, `WITH items AS (
			SELECT 'quiz:' || a.id::text AS key, q.topic_id FROM live.attempts a JOIN live.sessions se ON se.id = a.session_id JOIN quiz.quizzes q ON q.id = se.quiz_id
				WHERE a.user_id = $1 AND se.classroom_id::text = $2
			UNION ALL SELECT 'tutorial:' || t.id::text, t.topic_id FROM tutorial.runs r JOIN tutorial.tutorials t ON t.id = r.tutorial_id WHERE r.user_id = $1
			UNION ALL SELECT 'presentation:' || p.id::text, p.topic_id FROM presentation.viewers v JOIN presentation.presentations p ON p.id = v.presentation_id WHERE v.user_id = $1
			UNION ALL SELECT 'offline:' || o.id::text, o.topic_id FROM grading.offline_assignments o WHERE o.classroom_id::text = $2
		)
		SELECT i.key, tp.id::text, tp.name, m.id::text, m.name FROM items i
		JOIN content.topics tp ON tp.id = i.topic_id JOIN content.modules m ON m.id = tp.module_id
		WHERE m.classroom_id::text = $2`, userID, classroomID)
	if err != nil {
		return err
	}
	places := map[string]Done{}
	if err := each(rows, func(r pgx.Rows) error {
		var key string
		var d Done
		if err := r.Scan(&key, &d.TopicID, &d.Topic, &d.ModuleID, &d.Module); err != nil {
			return err
		}
		places[key] = d
		return nil
	}); err != nil {
		return err
	}
	for i := range w.Completed {
		d := &w.Completed[i]
		p := places[d.Kind+":"+d.ID]
		d.TopicID, d.Topic, d.ModuleID, d.Module = p.TopicID, p.Topic, p.ModuleID, p.Module
	}
	return nil
}

func (s *Service) completedQuizzes(ctx context.Context, userID, classroomID string, w *ClassroomWork) error {
	if s.finished == nil {
		return nil
	}
	quizzes, err := s.finished(ctx, userID, classroomID)
	if err != nil {
		return err
	}
	for _, q := range quizzes {
		d := Done{Kind: "quiz", ID: q.AttemptID, Title: q.Title, At: q.At, Status: q.State, Released: q.Released}
		if err := s.pool.QueryRow(ctx, `SELECT count(*)::int FROM live.attempts o JOIN live.attempts a ON a.session_id = o.session_id AND a.user_id = o.user_id
			WHERE o.id::text = $1`, q.AttemptID).Scan(&d.Tries); err != nil {
			return err
		}
		if d.Tries > 1 {
			if err := s.pool.QueryRow(ctx, `SELECT coalesce(se.settings->>'tries_count',
					(SELECT l->>'tries_count' FROM jsonb_array_elements(se.snapshot->'layers') WITH ORDINALITY x (l, n) WHERE l ? 'tries_count' ORDER BY n DESC LIMIT 1),
					se.snapshot->'base'->>'tries_count', '')
				FROM live.attempts o JOIN live.sessions se ON se.id = o.session_id WHERE o.id::text = $1`, q.AttemptID).Scan(&d.TriesCount); err != nil {
				return err
			}
			if d.TriesCount == "highest" {
				d.TriesCount = ""
			}
		}
		if q.Released {
			d.Href = "/my/results/" + q.AttemptID
			var score, max, pct float64
			var passed, complete bool
			err := s.pool.QueryRow(ctx, `SELECT score::float8, max_score::float8, pct::float8, passed, complete FROM eval.results WHERE attempt_id::text = $1`, q.AttemptID).
				Scan(&score, &max, &pct, &passed, &complete)
			if err == nil && d.TriesCount != "" {
				err = s.countedTries(ctx, q.AttemptID, d.TriesCount, &score, &max, &pct, &passed, &complete)
			}
			switch {
			case errors.Is(err, pgx.ErrNoRows) || (err == nil && !complete):
				d.Pending = true
			case err != nil:
				return err
			default:
				d.Score, d.Max, d.Pct, d.Passed = &score, &max, &pct, &passed
			}
		}
		w.Completed = append(w.Completed, d)
	}
	return nil
}

// countedTries replaces the best try's mark with the average of the marked
// tries, or the latest try's mark, when the teacher chose so (D-204).
func (s *Service) countedTries(ctx context.Context, attemptID, count string, score, max, pct *float64, passed, complete *bool) error {
	var q string
	if count == "average" {
		q = `SELECT avg(r.score)::float8, max(r.max_score)::float8, avg(r.pct)::float8, avg(r.pct) >= max(r.pass_mark_pct), true
			FROM live.attempts o JOIN live.attempts a ON a.session_id = o.session_id AND a.user_id = o.user_id
			JOIN eval.results r ON r.attempt_id = a.id AND r.complete WHERE o.id::text = $1 HAVING count(*) > 0`
	} else {
		q = `SELECT r.score::float8, r.max_score::float8, r.pct::float8, r.passed, r.complete
			FROM live.attempts o JOIN live.attempts a ON a.session_id = o.session_id AND a.user_id = o.user_id
			JOIN eval.results r ON r.attempt_id = a.id WHERE o.id::text = $1 ORDER BY coalesce(a.submitted_at, a.created_at) DESC LIMIT 1`
	}
	err := s.pool.QueryRow(ctx, q, attemptID).Scan(score, max, pct, passed, complete)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // no marked try yet: keep the shown one
	}
	return err
}

// completedLessons adds finished tutorials and presentations. A tutorial's
// score shows unless the teacher releases marks and hasn't yet.
func (s *Service) completedLessons(ctx context.Context, userID, classroomID string, w *ClassroomWork) error {
	if err := s.completedTutorials(ctx, userID, classroomID, w); err != nil {
		return err
	}
	rows, err := s.pool.Query(ctx, `SELECT p.id::text, p.title, v.finished_at
		FROM presentation.viewers v JOIN presentation.presentations p ON p.id = v.presentation_id
		JOIN content.topics tp ON tp.id = p.topic_id JOIN content.modules m ON m.id = tp.module_id
		WHERE v.user_id = $1 AND m.classroom_id::text = $2 AND v.finished_at IS NOT NULL
		LIMIT 500`, userID, classroomID)
	if err != nil {
		return err
	}
	return each(rows, func(r pgx.Rows) error {
		d := Done{Kind: "presentation", Status: "finished"}
		var at time.Time
		if err := r.Scan(&d.ID, &d.Title, &at); err != nil {
			return err
		}
		d.At, d.Href = &at, "/slides/"+d.ID
		w.Completed = append(w.Completed, d)
		return nil
	})
}

// tutorialTry is one finished run of a tutorial.
type tutorialTry struct {
	score   float64
	pending bool
	at      time.Time
}

// countedTry is the mark that counts over a student's finished tries
// (D-206): the highest, the average or the latest. Tries still being marked
// count only when nothing else is marked; then the result is pending.
func countedTry(tries []tutorialTry, count string) (score float64, at time.Time, pending bool) {
	var marked []tutorialTry
	for _, t := range tries {
		if t.at.After(at) {
			at = t.at
		}
		if !t.pending {
			marked = append(marked, t)
		}
	}
	if count == "latest" {
		for _, t := range tries {
			if t.at.Equal(at) {
				return t.score, at, t.pending
			}
		}
	}
	if len(marked) == 0 {
		return 0, at, true
	}
	if count == "average" {
		for _, t := range marked {
			score += t.score
		}
		return score / float64(len(marked)), at, false
	}
	for _, t := range marked {
		score = max(score, t.score)
	}
	return score, at, false
}

// completedTutorials adds each finished tutorial once, with the mark that
// counts over the student's tries. The mark shows unless the teacher releases
// marks and hasn't yet.
func (s *Service) completedTutorials(ctx context.Context, userID, classroomID string, w *ClassroomWork) error {
	rows, err := s.pool.Query(ctx, `SELECT t.id::text, t.title, r.finished_at, t.feedback <> 'release' OR t.released_at IS NOT NULL,
			coalesce((SELECT sum(a.score) FROM tutorial.answers a WHERE a.run_id = r.id), 0)::float8,
			coalesce((SELECT sum(x.marks) FROM quiz.questions x WHERE x.quiz_id = t.quiz_id), 0)::float8,
			EXISTS (SELECT 1 FROM tutorial.answers a WHERE a.run_id = r.id AND a.status = 'pending'), t.tries_count
		FROM tutorial.runs r JOIN tutorial.tutorials t ON t.id = r.tutorial_id
		JOIN content.topics tp ON tp.id = t.topic_id JOIN content.modules m ON m.id = tp.module_id
		WHERE r.user_id = $1 AND m.classroom_id::text = $2 AND r.finished_at IS NOT NULL
		ORDER BY t.id, r.try LIMIT 2000`, userID, classroomID)
	if err != nil {
		return err
	}
	type acc struct {
		d     Done
		max   float64
		count string
		tries []tutorialTry
	}
	var order []string
	byID := map[string]*acc{}
	if err := each(rows, func(r pgx.Rows) error {
		var d Done
		var x tutorialTry
		var mx float64
		var count string
		if err := r.Scan(&d.ID, &d.Title, &x.at, &d.Released, &x.score, &mx, &x.pending, &count); err != nil {
			return err
		}
		a := byID[d.ID]
		if a == nil {
			d.Kind, d.Status, d.Href = "tutorial", "finished", "/learn/"+d.ID
			a = &acc{d: d, max: mx, count: count}
			byID[d.ID] = a
			order = append(order, d.ID)
		}
		a.tries = append(a.tries, x)
		return nil
	}); err != nil {
		return err
	}
	for _, id := range order {
		a := byID[id]
		d := a.d
		score, at, pending := countedTry(a.tries, a.count)
		d.At = &at
		if n := len(a.tries); n > 1 {
			d.Tries = n
			if a.count != "highest" {
				d.TriesCount = a.count
			}
		}
		if d.Released && a.max > 0 {
			if pending {
				d.Pending = true
			} else {
				mx := a.max
				pct := float64(int64(score/mx*1000+0.5)) / 10
				d.Score, d.Max, d.Pct = &score, &mx, &pct
			}
		}
		w.Completed = append(w.Completed, d)
	}
	return nil
}

// offline adds offline assignments (D-159): ones still to come are due by
// their date (or undated); once the teacher releases the marks, they're done,
// with the student's mark - their own, or their group's.
func (s *Service) offline(ctx context.Context, userID, classroomID string, w *ClassroomWork) error {
	now := s.now()
	rows, err := s.pool.Query(ctx, `SELECT a.id::text, a.title, a.due_at, a.released_at, a.max_marks::float8,
			coalesce((SELECT m.score FROM grading.offline_marks m WHERE m.assignment_id = a.id AND m.user_id = e.user_id),
				(SELECT g.score FROM content.enrolment_categories ec JOIN content.categories c ON c.id = ec.category_id
					JOIN grading.offline_group_marks g ON g.category_id = c.id AND g.assignment_id = a.id
					WHERE ec.enrolment_id = e.id AND a.mode = 'group' ORDER BY c.position, lower(c.name) LIMIT 1))::float8
		FROM grading.offline_assignments a
		JOIN content.enrolments e ON e.classroom_id = a.classroom_id AND e.user_id = $1 AND e.status = 'active'
		WHERE a.classroom_id::text = $2
		LIMIT 500`, userID, classroomID)
	if err != nil {
		return err
	}
	return each(rows, func(r pgx.Rows) error {
		var id, title string
		var due, released *time.Time
		var max float64
		var score *float64
		if err := r.Scan(&id, &title, &due, &released, &max, &score); err != nil {
			return err
		}
		href := "/my/offline/" + id
		if released != nil {
			d := Done{Kind: "offline", ID: id, Title: title, At: released, Status: "finished", Released: true, Href: href}
			if score != nil {
				pct := float64(int64(*score/max*1000+0.5)) / 10
				m := max
				d.Score, d.Max, d.Pct = score, &m, &pct
			}
			w.Completed = append(w.Completed, d)
			return nil
		}
		it := Item{Kind: "offline", ID: id, Title: title, Href: href, Status: "due"}
		switch {
		case due == nil:
		case due.Before(now):
			return nil // handed in, or not: the teacher marks it
		case due.Sub(now) <= dueSoon:
			it.Status, it.At = "due_soon", due
		default:
			it.At = due
		}
		w.Due = append(w.Due, it)
		return nil
	})
}

func (s *Service) classroomRoute(w http.ResponseWriter, r *http.Request) error {
	work, err := s.Classroom(r.Context(), auth.MustUser(r.Context()).ID, chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, work)
	return nil
}
