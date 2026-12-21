package live

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/quiz"
	"github.com/nadun96/quizplatform/internal/settings"
)

// QuestionProgress is one question of a running session (D-198): how many
// have it, how many are on it now, and the answers saved so far.
type QuestionProgress struct {
	Question  quiz.Question
	Effective settings.Effective
	Given     int // students whose quiz has the question
	Here      int // of those, students looking at it now
	Answers   []SavedAnswer
}

type SavedAnswer struct {
	AttemptID string
	Response  quiz.Response
	At        time.Time
}

// SessionProgress is what a session's answers look like so far.
type SessionProgress struct {
	Title, Status string
	States        map[string]int
	Questions     []QuestionProgress // those somebody has, in the quiz's order
}

// Progress reads every current attempt's saved answers, finished or not.
// Attempts that were ended for breaking the rules count in States only.
func (s *Service) Progress(ctx context.Context, teacherID, sessionID string) (SessionProgress, error) {
	sess, err := s.ownedSession(ctx, teacherID, sessionID)
	if err != nil {
		return SessionProgress{}, err
	}
	v := s.sessionView(sess)
	p := SessionProgress{Title: v.Title, Status: v.Status, States: map[string]int{}}
	rows, err := s.pool.Query(ctx, `SELECT `+attemptCols+` FROM live.attempts a WHERE a.session_id=$1 AND a.superseded_at IS NULL`, sessionID)
	if err != nil {
		return p, err
	}
	attempts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Attempt, error) { return scanAttempt(r) })
	if err != nil {
		return p, err
	}
	all := make([]QuestionProgress, len(v.Snapshot.Questions))
	at := make(map[string]int, len(all))
	for i := range v.Snapshot.Questions {
		q := v.Snapshot.Questions[i]
		all[i] = QuestionProgress{Question: q, Effective: v.Effective(&q, settings.Overrides{})}
		at[q.ID] = i
	}
	for _, a := range attempts {
		p.States[a.State]++
		if a.State == StateInvalidated {
			continue
		}
		for n, i := range a.Order {
			all[i].Given++
			if n == a.Current && (a.State == StateInProgress || a.State == StatePaused) {
				all[i].Here++
			}
		}
	}
	saved, err := s.pool.Query(ctx, `SELECT x.question_id, x.attempt_id, x.response, x.saved_at
		FROM live.answers x JOIN live.attempts a ON a.id = x.attempt_id
		WHERE a.session_id=$1 AND a.superseded_at IS NULL AND a.state <> 'invalidated'`, sessionID)
	if err != nil {
		return p, err
	}
	defer saved.Close()
	for saved.Next() {
		var qid string
		var raw []byte
		var x SavedAnswer
		if err := saved.Scan(&qid, &x.AttemptID, &raw, &x.At); err != nil {
			return p, err
		}
		if err := json.Unmarshal(raw, &x.Response); err != nil {
			return p, err
		}
		if i, ok := at[qid]; ok {
			all[i].Answers = append(all[i].Answers, x)
		}
	}
	if err := saved.Err(); err != nil {
		return p, err
	}
	for _, q := range all {
		if q.Given > 0 || len(attempts) == 0 {
			p.Questions = append(p.Questions, q)
		}
	}
	return p, nil
}
