package analytics

import (
	"context"
	"math"
	"sync"
	"time"

	"github.com/nadun96/quizplatform/internal/ask"
	"github.com/nadun96/quizplatform/internal/eval"
	"github.com/nadun96/quizplatform/internal/live"
	"github.com/nadun96/quizplatform/internal/poll"
	"github.com/nadun96/quizplatform/internal/quiz"
)

// Live progress and results of a quiz session, for its teachers (D-198):
// what a poll shows while it runs, for an exam. Answers count as they are
// saved, before anyone hands in, and nobody is named.

// ProgressSource is the slice of the live module this needs.
type ProgressSource interface {
	Progress(ctx context.Context, teacherID, sessionID string) (live.SessionProgress, error)
}

// SetProgress connects it.
func (s *Service) SetProgress(p ProgressSource) { s.progress = p }

type ProgressQuestion struct {
	// Question and Key are in a poll's shape, so the poll's charts draw them.
	Question ask.Question `json:"question"`
	Code     string       `json:"code"`
	Key      *ask.Key     `json:"key"`
	Given    int          `json:"given"`
	Here     int          `json:"here"`
	Answered int          `json:"answered"`
	RightPct *float64     `json:"right_pct"` // of those who answered; nil without an answer key
	Result   poll.Result  `json:"result"`
}

type ProgressView struct {
	Title     string             `json:"title"`
	Status    string             `json:"status"`
	States    map[string]int     `json:"states"`
	Questions []ProgressQuestion `json:"questions"`
	RefreshMs int                `json:"refresh_ms"`
	UpdatedAt int64              `json:"updated_at"`
}

func askChoices(cs []quiz.Choice) []ask.Choice {
	out := make([]ask.Choice, 0, len(cs))
	for _, c := range cs {
		out = append(out, ask.Choice{ID: c.ID, Text: c.Text})
	}
	return out
}

// asPoll is a quiz question and its key in a poll's shape.
func asPoll(q quiz.Question) (ask.Question, *ask.Key) {
	a := q.Ask()
	a.Body.Format = q.Body.Format
	if q.Type.IsInput() {
		return a, q.Key.Input
	}
	b := q.Body
	a.Body = ask.Body{Format: b.Format, Options: askChoices(b.Options), Left: askChoices(b.Left), Right: askChoices(b.Right), Zones: askChoices(b.Zones), Blanks: b.Blanks}
	k := q.Key
	if k.Any || (len(k.Correct) == 0 && len(k.Pairs) == 0 && len(k.Blanks) == 0 && len(k.Order) == 0) {
		return a, nil
	}
	return a, &ask.Key{Correct: k.Correct, Pairs: k.Pairs, Blanks: k.Blanks, Order: k.Order, CaseSensitive: k.CaseSensitive}
}

func asAnswer(r quiz.Response) ask.Answer {
	if r.Input != nil {
		return *r.Input
	}
	a := ask.Answer{Selected: r.Selected, Pairs: r.Pairs, Blanks: r.Blanks, Order: r.Order}
	if r.Text != "" {
		a.Text = &r.Text
	}
	return a
}

func progressQuestion(p live.QuestionProgress) ProgressQuestion {
	q, key := asPoll(p.Question)
	out := ProgressQuestion{Question: q, Code: p.Question.Code, Key: key, Given: p.Given, Here: p.Here}
	byKey := key != nil && eval.Method(p.Question, p.Effective.EvaluationMethod) == "key"
	right := 0
	entries := make([]poll.Entry, 0, len(p.Answers))
	for _, x := range p.Answers {
		if !eval.Answered(&x.Response) {
			continue
		}
		entries = append(entries, poll.Entry{ParticipantID: x.AttemptID, Value: asAnswer(x.Response), At: x.At})
		if byKey && eval.MarkByKey(p.Question, &x.Response).Correct {
			right++
		}
	}
	out.Answered = len(entries)
	if byKey && out.Answered > 0 {
		v := math.Round(float64(right) / float64(out.Answered) * 100)
		out.RightPct = &v
	}
	out.Result = poll.Aggregate(q, entries, nil, false)
	return out
}

type progressCache struct {
	mu sync.Mutex
	m  map[string]progressAt
}
type progressAt struct {
	at   time.Time
	view ProgressView
}

// Progress is the view, at most two seconds old. The owner is part of the
// key, so a kept view is only ever given to a teacher it was made for.
func (s *Service) Progress(ctx context.Context, teacherID, sessionID string) (ProgressView, error) {
	now, key := s.now(), teacherID+"/"+sessionID
	s.kept.mu.Lock()
	k, ok := s.kept.m[key]
	s.kept.mu.Unlock()
	if age := now.Sub(k.at); ok && age >= 0 && age < liveCache {
		return k.view, nil
	}
	p, err := s.progress.Progress(ctx, teacherID, sessionID)
	if err != nil {
		return ProgressView{}, err
	}
	v := ProgressView{Title: p.Title, Status: p.Status, States: p.States, Questions: make([]ProgressQuestion, 0, len(p.Questions)), RefreshMs: liveRefresh, UpdatedAt: now.UnixMilli()}
	if p.Status == live.SessionEnded {
		v.RefreshMs = 30000
	}
	for _, q := range p.Questions {
		v.Questions = append(v.Questions, progressQuestion(q))
	}
	s.kept.mu.Lock()
	if s.kept.m == nil || len(s.kept.m) > 500 {
		s.kept.m = map[string]progressAt{}
	}
	s.kept.m[key] = progressAt{now, v}
	s.kept.mu.Unlock()
	return v, nil
}
