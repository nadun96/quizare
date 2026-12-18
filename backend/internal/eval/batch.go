package eval

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/platform/jobs"
	"github.com/nadun96/quizplatform/internal/quiz"
)

// AI batches (D-179). By default an answer goes to the AI as its student
// hands in. A teacher can have the AI wait, and mark the whole class together
// when the session ends, when they start it, or at a time they choose.
// Waiting answers are pending marks with ai_wait set.

// waits says whether the AI should wait now. "" (a session older than the
// setting) is the default, at once.
func waits(mode string, ended bool) bool {
	return mode == "manual" || (mode == "on_session_end" && !ended)
}

// CriterionMark is the mark for one part of the rubric (D-180).
type CriterionMark struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Score   float64 `json:"score"`
	Max     float64 `json:"max"`
	Comment string  `json:"comment,omitempty"`
}

// criteriaMarks checks a teacher's marks per criterion and adds them up.
func criteriaMarks(cs []quiz.Criterion, in map[string]float64) ([]CriterionMark, float64, error) {
	var out []CriterionMark
	total := 0.0
	for _, c := range cs {
		v, ok := in[c.ID]
		if !ok || math.IsNaN(v) || v < 0 || v > c.Marks {
			return nil, 0, httpx.Invalid(map[string]string{"criteria": "give each criterion a mark between 0 and its maximum"})
		}
		v = math.Round(v*100) / 100
		out = append(out, CriterionMark{ID: c.ID, Name: c.Name, Score: v, Max: c.Marks})
		total += v
	}
	if len(out) == 0 || len(in) != len(out) {
		return nil, 0, httpx.Invalid(map[string]string{"criteria": "these aren't this question's criteria"})
	}
	return out, math.Round(total*100) / 100, nil
}

// BatchArgs runs a session's waiting AI work. At is the time the teacher
// chose, so a job whose batch was moved or cancelled does nothing; 0 is the
// batch at the session's end.
type BatchArgs struct {
	SessionID string `json:"session_id"`
	At        int64  `json:"at"`
}

func (BatchArgs) Kind() string { return "ai_batch" }
func (BatchArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, Queue: jobs.QueueDefault}
}

type BatchWorker struct {
	river.WorkerDefaults[BatchArgs]
	Service *Service
}

func (w *BatchWorker) Work(ctx context.Context, job *river.Job[BatchArgs]) error {
	return w.Service.Batch(ctx, job.Args)
}

// batchAtEnd queues the batch of a session that ends. It starts a little
// later, so attempts handed in by the ending itself are waiting by then; any
// after that see the session has ended and go to the AI at once.
func (s *Service) batchAtEnd(ctx context.Context, tx pgx.Tx, sessionID string) error {
	_, err := s.jobs.InsertTx(ctx, tx, BatchArgs{SessionID: sessionID}, &river.InsertOpts{ScheduledAt: s.now().Add(15 * time.Second)})
	return err
}

// Batch is the job: it runs unless the batch was cancelled or moved.
func (s *Service) Batch(ctx context.Context, a BatchArgs) error {
	if a.At == 0 {
		eff, err := s.attempts.SessionTeamRules(ctx, a.SessionID)
		if errors.Is(err, httpx.ErrNotFound) {
			return nil // deleted meanwhile
		}
		if err != nil || eff.AIMarking != "on_session_end" {
			return err
		}
		_, err = s.runBatch(ctx, a.SessionID, "")
		return err
	}
	var at *time.Time
	err := s.pool.QueryRow(ctx, `SELECT run_at FROM eval.ai_batches WHERE session_id=$1`, a.SessionID).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (at == nil || at.Unix() != a.At)) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = s.runBatch(ctx, a.SessionID, "")
	return err
}

// runBatch sends a session's waiting answers to the AI's queue, an attempt at
// a time so a large class doesn't hold one long transaction. only limits it to
// "mark" or "feedback"; "" is both.
func (s *Service) runBatch(ctx context.Context, sessionID, only string) (int, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT m.attempt_id::text FROM eval.marks m JOIN live.attempts a ON a.id = m.attempt_id
		WHERE a.session_id=$1 AND m.ai_wait <> '' AND ($2 = '' OR m.ai_wait = $2)`, sessionID, only)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	queued := 0
	for _, id := range ids {
		n, err := s.batchAttempt(ctx, id, only)
		if err != nil {
			return queued, err
		}
		queued += n
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO eval.ai_batches(session_id, ran_at, queued) VALUES ($1, $2, $3)
		ON CONFLICT (session_id) DO UPDATE SET run_at=CASE WHEN $4 = '' THEN NULL ELSE eval.ai_batches.run_at END, ran_at=EXCLUDED.ran_at, queued=EXCLUDED.queued`, sessionID, s.now(), queued, only)
	return queued, err
}

func (s *Service) batchAttempt(ctx context.Context, attemptID, only string) (int, error) {
	d, err := s.attempts.MarkingData(ctx, attemptID)
	if errors.Is(err, httpx.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	queued := 0
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		queued = 0
		rows, err := tx.Query(ctx, `SELECT question_id::text, ai_wait FROM eval.marks WHERE attempt_id=$1 AND ai_wait <> '' AND ($2 = '' OR ai_wait = $2) FOR UPDATE`, attemptID, only)
		if err != nil {
			return err
		}
		waiting := map[string]string{}
		for rows.Next() {
			var q, mode string
			if err := rows.Scan(&q, &mode); err != nil {
				rows.Close()
				return err
			}
			waiting[q] = mode
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, it := range d.Items {
			mode := waiting[it.Question.ID]
			if mode == "" {
				continue
			}
			ok := false
			if s.llm != nil && Answered(it.Response) {
				if ok, err = s.llm.EnqueueTx(ctx, tx, LLMRequest{TeacherID: d.TeacherID, AttemptID: attemptID, QuestionID: it.Question.ID,
					Mode: mode, KeyID: it.Effective.LLMKeyID, Model: it.Effective.LLMModel}); err != nil {
					return err
				}
			}
			if ok {
				queued++
			}
			// Without a usable key the teacher marks it (BR-11).
			if _, err := tx.Exec(ctx, `UPDATE eval.marks SET ai_wait='', status = CASE WHEN ai_wait='mark' AND NOT $3 AND status='pending'
				THEN 'needs_manual' ELSE status END, updated_at=now() WHERE attempt_id=$1 AND question_id=$2`, attemptID, it.Question.ID, ok); err != nil {
				return err
			}
		}
		return nil
	})
	return queued, err
}

// BatchState is what the results page shows about a session's AI marking.
type BatchState struct {
	Mode    string     `json:"mode"`    // on_submit, on_session_end or manual
	Waiting int        `json:"waiting"` // answers waiting for a batch
	InQueue int        `json:"in_queue"`
	RunAt   *time.Time `json:"run_at"`
	RanAt   *time.Time `json:"ran_at"`
	Queued  int        `json:"queued"` // by the last batch
}

func (s *Service) BatchState(ctx context.Context, teacherID, sessionID string) (BatchState, error) {
	eff, err := s.attempts.TeamRules(ctx, teacherID, sessionID) // the session's teachers only
	if err != nil {
		return BatchState{}, err
	}
	st := BatchState{Mode: eff.AIMarking}
	if st.Mode == "" {
		st.Mode = "on_submit"
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE m.ai_wait <> ''), count(*) FILTER (WHERE m.ai_wait = '' AND m.status='pending')
		FROM eval.marks m JOIN live.attempts a ON a.id = m.attempt_id WHERE a.session_id=$1`, sessionID).Scan(&st.Waiting, &st.InQueue); err != nil {
		return st, err
	}
	err = s.pool.QueryRow(ctx, `SELECT run_at, ran_at, queued FROM eval.ai_batches WHERE session_id=$1`, sessionID).Scan(&st.RunAt, &st.RanAt, &st.Queued)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return st, err
}

// BatchInput starts the AI batch now, or at a time. FeedbackFor first asks
// for AI feedback on the answers to these questions, whatever the quiz's
// feedback setting was when the session ran (D-180).
type BatchInput struct {
	At          *time.Time `json:"at"`
	FeedbackFor []string   `json:"feedback_for"`
}

func (s *Service) StartBatch(ctx context.Context, teacherID, sessionID string, in BatchInput) (BatchState, error) {
	if _, err := s.attempts.TeamRules(ctx, teacherID, sessionID); err != nil {
		return BatchState{}, err
	}
	if in.At != nil && (in.At.Before(s.now().Add(-time.Minute)) || in.At.After(s.now().AddDate(0, 0, 60))) {
		return BatchState{}, httpx.Invalid(map[string]string{"at": "choose a time in the next 60 days"})
	}
	if len(in.FeedbackFor) > 1000 {
		return BatchState{}, httpx.Invalid(map[string]string{"feedback_for": "too many questions"})
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if len(in.FeedbackFor) > 0 {
			// Answers still to be marked by the AI get feedback with the mark.
			if _, err := tx.Exec(ctx, `UPDATE eval.marks m SET ai_wait='feedback' FROM live.attempts a
				WHERE a.id = m.attempt_id AND a.session_id=$1 AND a.state IN ('submitted','invalidated') AND live.counted(a.id)
				AND m.question_id::text = ANY($2) AND m.status IN ('marked','overridden') AND m.ai_wait=''`, sessionID, in.FeedbackFor); err != nil {
				return err
			}
		}
		var at *time.Time
		if in.At != nil {
			t := in.At.UTC().Truncate(time.Second)
			at = &t
			if _, err := s.jobs.InsertTx(ctx, tx, BatchArgs{SessionID: sessionID, At: t.Unix()}, &river.InsertOpts{ScheduledAt: t}); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eval.ai_batches(session_id, run_at, requested_by) VALUES ($1,$2,$3)
			ON CONFLICT (session_id) DO UPDATE SET run_at=coalesce(EXCLUDED.run_at, eval.ai_batches.run_at), requested_by=EXCLUDED.requested_by`, sessionID, at, teacherID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "ai_batch_requested", "session", sessionID, in)
	})
	if err != nil {
		return BatchState{}, err
	}
	if in.At == nil {
		only := ""
		if len(in.FeedbackFor) > 0 {
			only = "feedback" // asking for feedback doesn't start marking that waits
		}
		if _, err := s.runBatch(ctx, sessionID, only); err != nil {
			return BatchState{}, err
		}
	}
	return s.BatchState(ctx, teacherID, sessionID)
}

// CancelBatch takes back a scheduled batch; its answers keep waiting.
func (s *Service) CancelBatch(ctx context.Context, teacherID, sessionID string) (BatchState, error) {
	if _, err := s.attempts.TeamRules(ctx, teacherID, sessionID); err != nil {
		return BatchState{}, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE eval.ai_batches SET run_at=NULL WHERE session_id=$1`, sessionID); err != nil {
		return BatchState{}, err
	}
	return s.BatchState(ctx, teacherID, sessionID)
}

// KnownScore is an answer's mark now, for feedback that must agree with it.
func (s *Service) KnownScore(ctx context.Context, attemptID, questionID string) (*float64, error) {
	var v *float64
	err := s.pool.QueryRow(ctx, `SELECT score FROM eval.marks WHERE attempt_id=$1 AND question_id=$2`, attemptID, questionID).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return v, err
}
