package poll

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Poll sessions (D-173). Opening a poll starts a run; closing it ends the run
// and keeps, with it, who took part and every answer and score. "Run again"
// clears the answers for a fresh start, while each earlier run keeps its
// report. Marks in the class report count every run.

// Run is one time a poll was open.
type Run struct {
	ID           string     `json:"id"`
	PollID       string     `json:"poll_id"`
	N            int        `json:"n"`
	StartedAt    time.Time  `json:"started_at"`
	EndedAt      *time.Time `json:"ended_at"`
	Participants int        `json:"participants"`
	Answers      int        `json:"answers"`
	Kept         bool       `json:"kept"` // its answers were kept when it ended
}

// RunReport is a run with what was kept.
type RunReport struct {
	Run
	Questions []RunQuestion    `json:"questions"`
	People    []RunParticipant `json:"people"`
	Title     string           `json:"title"`
	// For a printed paper's header and marks (D-183).
	ClassroomID *string `json:"classroom_id"`
	Scoring     bool    `json:"scoring"`
}

// RunQuestion is a question as it was in the run.
type RunQuestion struct {
	ID     string          `json:"id"`
	Text   string          `json:"text"`
	Type   string          `json:"type"`
	Points float64         `json:"points"`
	Body   json.RawMessage `json:"body,omitempty"` // its options, to name the choices
	Key    *Key            `json:"key,omitempty"`  // its right answer, in runs since D-183
}

// RunParticipant is one person's part in a run.
type RunParticipant struct {
	ID      string                     `json:"id"`
	UserID  *string                    `json:"user_id"`
	Name    string                     `json:"name"`
	Score   float64                    `json:"score"`
	Answers map[string]json.RawMessage `json:"answers"`
	// Scores by question, in runs since D-183.
	Scores map[string]float64 `json:"scores,omitempty"`
	// Feedback the AI gave, by question (D-182).
	Feedback map[string]string `json:"feedback,omitempty"`
}

// snapshotSQL is poll $1 as it stands: its questions, and each person's
// answers, scores and feedback.
const snapshotSQL = `jsonb_build_object(
	'questions', coalesce((SELECT jsonb_agg(jsonb_build_object('id', q.id, 'text', q.text, 'type', q.type, 'points', q.points, 'body', q.body, 'key', q.key) ORDER BY q.position)
		FROM poll.questions q WHERE q.poll_id = $1), '[]'::jsonb),
	'people', coalesce((SELECT jsonb_agg(jsonb_build_object('id', pa.id, 'user_id', pa.user_id, 'name', coalesce(u.name, pa.nickname, ''),
			'score', coalesce((SELECT sum(r.score) FROM poll.responses r WHERE r.participant_id = pa.id AND NOT r.hidden), 0),
			'answers', coalesce((SELECT jsonb_object_agg(r.question_id, r.value) FROM poll.responses r WHERE r.participant_id = pa.id), '{}'::jsonb),
			'scores', coalesce((SELECT jsonb_object_agg(r.question_id, r.score) FROM poll.responses r WHERE r.participant_id = pa.id AND r.score IS NOT NULL), '{}'::jsonb),
			'feedback', coalesce((SELECT jsonb_object_agg(f.question_id, f.text) FROM poll.feedback f WHERE f.participant_id = pa.id AND f.status = 'done'), '{}'::jsonb))
			ORDER BY pa.created_at)
		FROM poll.participants pa LEFT JOIN auth.users u ON u.id = pa.user_id WHERE pa.poll_id = $1), '[]'::jsonb))`

// Paper is the poll as it stands, to print (D-183): like a run's report, with
// the answers people have given so far. Their files can still be opened.
type Paper struct {
	Title       string           `json:"title"`
	ClassroomID *string          `json:"classroom_id"`
	Scoring     bool             `json:"scoring"`
	OpenedAt    *time.Time       `json:"opened_at"`
	Questions   []RunQuestion    `json:"questions"`
	People      []RunParticipant `json:"people"`
}

func (s *Service) PaperOf(ctx context.Context, teacherID, pollID string) (Paper, error) {
	p, err := s.ownedPoll(ctx, teacherID, pollID)
	if err != nil {
		return Paper{}, err
	}
	out := Paper{Title: p.Title, ClassroomID: p.ClassroomID, Scoring: p.Scoring, OpenedAt: p.OpenedAt}
	var raw []byte
	if err := s.pool.QueryRow(ctx, `SELECT `+snapshotSQL, p.ID).Scan(&raw); err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out)
}

// beginRun starts a run if none is open.
func beginRun(ctx context.Context, tx pgx.Tx, pollID string, at time.Time) error {
	_, err := tx.Exec(ctx, `INSERT INTO poll.runs (poll_id, n, started_at)
		SELECT $1, coalesce((SELECT max(n) FROM poll.runs WHERE poll_id = $1), 0) + 1, $2
		WHERE NOT EXISTS (SELECT 1 FROM poll.runs WHERE poll_id = $1 AND ended_at IS NULL)`, pollID, at)
	return err
}

// endRun ends the open run, keeping its participants and answers.
func endRun(ctx context.Context, tx pgx.Tx, pollID string, at time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE poll.runs SET ended_at = $2,
			participants = (SELECT count(*) FROM poll.participants x WHERE x.poll_id = $1),
			answers = (SELECT count(*) FROM poll.responses r WHERE r.poll_id = $1),
			snapshot = `+snapshotSQL+`
		WHERE poll_id = $1 AND ended_at IS NULL`, pollID, at)
	return err
}

// keepFeedback adds the AI's feedback to the last run, before its answers are
// cleared: some of it comes after the poll closed.
func keepFeedback(ctx context.Context, tx pgx.Tx, pollID string) error {
	_, err := tx.Exec(ctx, `UPDATE poll.runs x SET snapshot = jsonb_set(x.snapshot, '{people}', (
			SELECT coalesce(jsonb_agg(person || coalesce((SELECT jsonb_build_object('feedback', jsonb_object_agg(f.question_id, f.text))
					FROM poll.feedback f WHERE f.participant_id::text = person->>'id' AND f.status = 'done' HAVING count(*) > 0), '{}'::jsonb) ORDER BY n), '[]'::jsonb)
			FROM jsonb_array_elements(x.snapshot->'people') WITH ORDINALITY AS t(person, n)))
		WHERE x.poll_id = $1 AND x.snapshot IS NOT NULL AND x.n = (SELECT max(n) FROM poll.runs WHERE poll_id = $1)
			AND EXISTS (SELECT 1 FROM poll.feedback WHERE poll_id = $1)`, pollID)
	return err
}

// Runs lists a poll's runs, newest first.
func (s *Service) Runs(ctx context.Context, teacherID, pollID string) ([]Run, error) {
	if _, err := s.ownedPoll(ctx, teacherID, pollID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT id::text, poll_id::text, n, started_at, ended_at, participants, answers, snapshot IS NOT NULL
		FROM poll.runs WHERE poll_id = $1 ORDER BY n DESC`, pollID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Run, error) {
		var x Run
		return x, r.Scan(&x.ID, &x.PollID, &x.N, &x.StartedAt, &x.EndedAt, &x.Participants, &x.Answers, &x.Kept)
	})
}

// RunReportOf is a run's report, for the poll's teacher.
func (s *Service) RunReportOf(ctx context.Context, teacherID, runID string) (RunReport, error) {
	var rep RunReport
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT r.id::text, r.poll_id::text, r.n, r.started_at, r.ended_at, r.participants, r.answers, r.snapshot IS NOT NULL, r.snapshot, p.title, p.classroom_id::text, p.scoring
		FROM poll.runs r JOIN poll.polls p ON p.id = r.poll_id WHERE r.id::text = $1 AND p.teacher_id = $2`, runID, teacherID).
		Scan(&rep.ID, &rep.PollID, &rep.N, &rep.StartedAt, &rep.EndedAt, &rep.Participants, &rep.Answers, &rep.Kept, &raw, &rep.Title, &rep.ClassroomID, &rep.Scoring)
	if errors.Is(err, pgx.ErrNoRows) {
		return rep, httpx.ErrNotFound
	}
	if err != nil {
		return rep, err
	}
	rep.Questions, rep.People = []RunQuestion{}, []RunParticipant{}
	if len(raw) > 0 {
		var snap struct {
			Questions []RunQuestion    `json:"questions"`
			People    []RunParticipant `json:"people"`
		}
		if err := json.Unmarshal(raw, &snap); err != nil {
			return rep, err
		}
		if snap.Questions != nil {
			rep.Questions = snap.Questions
		}
		if snap.People != nil {
			rep.People = snap.People
		}
	}
	return rep, nil
}

// RunAgain starts a closed poll's next run with nobody in it: the answers so
// far stay with the run that ended.
func (s *Service) RunAgain(ctx context.Context, teacherID, pollID string) (*Poll, error) {
	p, err := s.ownedPoll(ctx, teacherID, pollID)
	if err != nil {
		return nil, err
	}
	if p.Status == "open" {
		return nil, httpx.Conflict("close this run first")
	}
	if p.Status == "draft" {
		return nil, httpx.Conflict("open the poll for its first run")
	}
	if err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := endRun(ctx, tx, pollID, s.now()); err != nil { // a run left open from before
			return err
		}
		if err := keepFeedback(ctx, tx, pollID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "poll_run_again", "poll", pollID, nil)
	}); err != nil {
		return nil, err
	}
	if err := s.Reset(ctx, teacherID, pollID); err != nil {
		return nil, err
	}
	return s.SetStatus(ctx, teacherID, pollID, "open")
}

func (s *Service) runRoutes(r chi.Router) {
	r.Method("GET", "/polls/{id}/runs", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		list, err := s.Runs(r.Context(), teacherID(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"runs": list})
		return nil
	}))
	r.Method("POST", "/polls/{id}/runs", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		p, err := s.RunAgain(r.Context(), teacherID(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, p)
		return nil
	}))
	r.Method("GET", "/polls/{id}/paper", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		p, err := s.PaperOf(r.Context(), teacherID(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, p)
		return nil
	}))
	r.Method("GET", "/poll-runs/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		rep, err := s.RunReportOf(r.Context(), teacherID(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, rep)
		return nil
	}))
}
