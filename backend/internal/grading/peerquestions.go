package grading

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

// PeerQuestion is a question of an activity a teacher can pick for answer
// review (D-208), with its rubric criteria to start the review's criteria from.
type PeerQuestion struct {
	ID       string      `json:"id"`
	Text     string      `json:"text"`
	Type     string      `json:"type"`
	Marks    float64     `json:"marks"`
	Criteria []Criterion `json:"criteria"`
}

// activityQuestions are the activity's questions in order: a session's from
// its snapshot, a tutorial's on its pages, a poll's.
func (s *Service) activityQuestions(ctx context.Context, a activity) ([]PeerQuestion, error) {
	var q string
	switch a.kind {
	case PeerSession:
		q = `SELECT x->>'id', coalesce(x->>'text', ''), coalesce(x->>'type', ''), coalesce((x->>'marks')::float8, 0), coalesce(x->'key'->'criteria', '[]')
			FROM live.sessions se CROSS JOIN LATERAL jsonb_array_elements(coalesce(se.snapshot->'questions', '[]')) WITH ORDINALITY j (x, n) WHERE se.id = $1 ORDER BY n`
	case PeerTutorial:
		q = `SELECT qu.id::text, qu.text, qu.type, qu.marks::float8, coalesce(qu.answer_key->'criteria', '[]')
			FROM tutorial.pages pg CROSS JOIN LATERAL unnest(pg.question_ids) WITH ORDINALITY u (qid, n) JOIN quiz.questions qu ON qu.id = u.qid
			WHERE pg.tutorial_id = $1 ORDER BY pg.position, n`
	case PeerPoll:
		q = `SELECT id::text, text, type, 0::float8, '[]'::jsonb FROM poll.questions WHERE poll_id = $1 ORDER BY position`
	default:
		return []PeerQuestion{}, nil
	}
	rows, err := s.pool.Query(ctx, q, a.id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PeerQuestion, error) {
		var p PeerQuestion
		var raw []byte
		if err := r.Scan(&p.ID, &p.Text, &p.Type, &p.Marks, &raw); err != nil {
			return p, err
		}
		var rubric []struct {
			ID    string  `json:"id"`
			Name  string  `json:"name"`
			Marks float64 `json:"marks"`
		}
		_ = json.Unmarshal(raw, &rubric)
		p.Criteria = []Criterion{}
		for _, c := range rubric {
			p.Criteria = append(p.Criteria, Criterion{ID: c.ID, Name: c.Name, Max: c.Marks})
		}
		return p, nil
	})
}

// pollWork is a poll participant's questions and answers.
func (s *Service) pollWork(ctx context.Context, participantID string) ([]PeerAnswer, error) {
	rows, err := s.pool.Query(ctx, `SELECT q.id::text, q.type, q.text, q.body, r.value FROM poll.participants p JOIN poll.questions q ON q.poll_id = p.poll_id
		LEFT JOIN poll.responses r ON r.participant_id = p.id AND r.question_id = q.id WHERE p.id = $1 ORDER BY q.position`, participantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PeerAnswer, error) {
		var id, typ, text string
		var body, value []byte
		if err := r.Scan(&id, &typ, &text, &body, &value); err != nil {
			return PeerAnswer{}, err
		}
		a := PeerAnswer{QuestionID: id, Question: map[string]any{"id": id, "type": typ, "text": text, "body": json.RawMessage(body), "poll": true}}
		if value != nil {
			a.Response = json.RawMessage(value)
		}
		return a, nil
	})
}
