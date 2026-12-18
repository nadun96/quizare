// Package exam conducts a poll as an exam (D-181): it makes a quiz of the
// poll's questions, so the poll gets what quizzes have: a waiting room, time
// limits, rules about leaving the page, marking by key, AI or hand, released
// results and a place in the gradebook.
package exam

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/nadun96/quizplatform/internal/ask"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/poll"
	"github.com/nadun96/quizplatform/internal/quiz"
	"github.com/nadun96/quizplatform/internal/settings"
)

type Polls interface {
	GetPoll(ctx context.Context, teacherID, id string) (*poll.Poll, error)
}

type Quizzes interface {
	CreateFromPoll(ctx context.Context, teacherID, topicID, pollID string, in quiz.QuizInput, qs []quiz.Question) (quiz.Quiz, error)
	FromPoll(ctx context.Context, teacherID, pollID string) ([]quiz.Quiz, error)
}

type Service struct {
	polls   Polls
	quizzes Quizzes
}

func NewService(p Polls, q Quizzes) *Service { return &Service{polls: p, quizzes: q} }

type Input struct {
	TopicID  string             `json:"topic_id"` // empty: the poll's own topic
	Title    string             `json:"title"`    // empty: the poll's title
	Settings settings.Overrides `json:"settings"` // the exam's rules, as a quiz has them
	// Marks for every question; 0 follows the poll's points, 100 to a mark.
	Marks float64 `json:"marks"`
}

// Note tells the teacher what to look at in a question before the exam.
type Note struct {
	Code string `json:"code"`
	Text string `json:"text"`
	// Kind: "any" (any answer earns the marks), "partial" (the key was only
	// partly given) or "manual" (marked by the AI or the teacher).
	Kind string `json:"kind"`
}

type Result struct {
	Quiz  quiz.Quiz `json:"quiz"`
	Notes []Note    `json:"notes"`
}

func choices(cs []ask.Choice) []quiz.Choice {
	if len(cs) == 0 {
		return nil
	}
	out := make([]quiz.Choice, len(cs))
	for i, c := range cs {
		out[i] = quiz.Choice{ID: c.ID, Text: c.Text}
	}
	return out
}

// Convert makes a quiz question of a poll question. note is empty when its
// answer key carried over whole.
func Convert(p ask.Question, code string, marks float64) (q quiz.Question, note *Note) {
	q = quiz.Question{Code: code, Type: quiz.Type(p.Type), Text: p.Text, Marks: marks, PartialCredit: p.Type != ask.Single}
	q.Body.Format = p.Body.Format
	if marks <= 0 {
		q.Marks = float64(p.Points) / 100
		if q.Marks <= 0 {
			q.Marks = 1
		}
	}
	if p.TimeLimitSec != nil && *p.TimeLimitSec > 0 {
		v := *p.TimeLimitSec
		q.Settings.QuestionTimeLimitSec = &v
	}
	if q.Type.IsInput() {
		b := p.Body
		q.Body.Input = &b
		if p.Key != nil {
			k := *p.Key
			q.Key.Input = &k
		}
	} else {
		q.Body.Options, q.Body.Left, q.Body.Right, q.Body.Zones = choices(p.Body.Options), choices(p.Body.Left), choices(p.Body.Right), choices(p.Body.Zones)
		q.Body.WordLimit = p.Body.MaxWords
		if k := p.Key; k != nil {
			q.Key = quiz.Key{Correct: k.Correct, Pairs: k.Pairs, Blanks: k.Blanks, Order: k.Order, CaseSensitive: k.CaseSensitive}
		}
	}
	if p.AI.Asked() { // the AI feedback the poll gives carries over (D-182)
		mode := "ai"
		q.Settings.FeedbackMode = &mode
		if g := p.AI.Guidance; g != "" {
			q.Settings.AIGuidance = &g
		}
		if q.Type.LLMAllowed() {
			q.Key.Rubric = p.AI.Rubric
		}
	}
	switch {
	case q.Type.IsMedia(), q.Type == quiz.Essay, q.Type == quiz.Code:
		note = &Note{Code: code, Kind: "manual"}
	case q.Type.IsOpinion():
		note = &Note{Code: code, Kind: "any"}
	case p.Key == nil && q.Type.LLMAllowed():
		llm := "llm"
		q.Settings.EvaluationMethod = &llm
		note = &Note{Code: code, Kind: "manual"}
	case p.Key == nil:
		q.Key.Any = true
		note = &Note{Code: code, Kind: "any"}
	case partKey(p):
		q.Key.Any = true
		note = &Note{Code: code, Kind: "partial"}
	}
	if note != nil {
		note.Text = strings.Join(strings.Fields(p.Text), " ")
		if r := []rune(note.Text); len(r) > 120 {
			note.Text = string(r[:120]) + "…"
		}
	}
	return q, note
}

// partKey: a poll may leave pairs or blanks unscored; a quiz scores them all.
func partKey(p ask.Question) bool {
	switch p.Type {
	case ask.Match:
		return len(p.Key.Pairs) < len(p.Body.Left)
	case ask.Drag:
		return len(p.Body.Zones) > 0 && len(p.Key.Pairs) < len(p.Body.Options)
	case ask.BlankOpt, ask.BlankText:
		for _, b := range p.Body.Blanks {
			if len(p.Key.Blanks[b]) == 0 {
				return true
			}
		}
	}
	return false
}

// Create makes the exam.
func (s *Service) Create(ctx context.Context, teacherID, pollID string, in Input) (Result, error) {
	p, err := s.polls.GetPoll(ctx, teacherID, pollID)
	if err != nil {
		return Result{}, err
	}
	f := map[string]string{}
	topic := in.TopicID
	if topic == "" && p.TopicID != nil {
		topic = *p.TopicID
	}
	if topic == "" {
		f["topic_id"] = "choose the course and topic the exam belongs to"
	}
	if len(p.Questions) == 0 {
		f["poll"] = "add questions to the poll first"
	}
	if in.Marks < 0 || in.Marks > 1000 {
		f["marks"] = "marks must be 0-1000"
	}
	if len(f) > 0 {
		return Result{}, httpx.Invalid(f)
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = p.Title
	}
	res := Result{Notes: []Note{}}
	qs := make([]quiz.Question, 0, len(p.Questions))
	for i, pq := range p.Questions {
		if p.Pacing != "presenter" {
			pq.TimeLimitSec = nil // the poll doesn't use it either
		}
		q, note := Convert(pq, fmt.Sprintf("Q%d", i+1), in.Marks)
		if note != nil {
			res.Notes = append(res.Notes, *note)
		}
		qs = append(qs, q)
	}
	res.Quiz, err = s.quizzes.CreateFromPoll(ctx, teacherID, topic, pollID, quiz.QuizInput{Title: &title, Settings: &in.Settings}, qs)
	return res, err
}

func (s *Service) TeacherRoutes(r chi.Router) {
	uid := func(r *http.Request) string { return auth.MustUser(r.Context()).ID }
	r.Method("POST", "/polls/{id}/exams", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in Input
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		res, err := s.Create(r.Context(), uid(r), chi.URLParam(r, "id"), in)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusCreated, res)
		return nil
	}))
	r.Method("GET", "/polls/{id}/exams", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		if _, err := s.polls.GetPoll(r.Context(), uid(r), chi.URLParam(r, "id")); err != nil {
			return err
		}
		list, err := s.quizzes.FromPoll(r.Context(), uid(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"exams": list})
		return nil
	}))
}
