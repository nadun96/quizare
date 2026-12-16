package quiz

import "github.com/nadun96/quizplatform/internal/platform/mix"

// Mixed is the student's view of a question outside a live session, where
// each attempt has its own order: matching choices and drag items are mixed,
// because the order the teacher wrote them in gives the answer away (D-178).
// The same seed always gives the same order, so a page can be loaded again.
func (q Question) Mixed(seed string) StudentQuestion {
	v := q.StudentView()
	id := func(c Choice) string { return c.ID }
	switch {
	case q.Type == Match:
		v.Body.Right = mix.Seeded(v.Body.Right, seed+q.ID, nil, id)
	case q.Type == Drag && len(q.Body.Zones) == 0:
		v.Body.Options = mix.Seeded(v.Body.Options, seed+q.ID, q.Key.Order, id)
	case q.Type == Drag:
		v.Body.Options = mix.Seeded(v.Body.Options, seed+q.ID, nil, id)
	}
	return v
}
