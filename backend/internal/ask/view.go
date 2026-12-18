package ask

import (
	"sort"
	"strconv"
	"strings"

	"github.com/nadun96/quizplatform/internal/platform/mix"
)

// Public is the question as a participant sees it before the answer is shown.
func (q Question) Public() Question {
	if q.Key != nil {
		q.Body = q.Mixed()
	} else {
		q.Points = 0 // nothing to score, so nothing to promise
	}
	q.Key = nil
	q.AIFeedback, q.AI = q.AI.Asked(), nil
	return q
}

// DescribeKey puts the right answer in words, or returns "" when there is none.
func (q Question) DescribeKey() string {
	k := q.Key
	if k == nil {
		return ""
	}
	switch q.Type {
	case ShortText:
		return strings.Join(k.Accepted, " / ")
	case Date, Time:
		return strings.Join(k.Accepted, " / ")
	case BlankOpt, BlankText:
		a := Answer{Blanks: map[string]string{}}
		for b, v := range k.Blanks {
			if len(v) > 0 {
				a.Blanks[b] = v[0]
			}
		}
		return q.Describe(a)
	}
	return q.Describe(Answer{Selected: k.Correct, Pairs: k.Pairs, Order: k.Order, Number: k.Value})
}

// Mixed is the question's body with matching choices and drag items mixed:
// in a scored question the teacher's order gives the answer away (D-178).
// Everyone sees the same order, so people can talk about what they see. A
// question with no key is an opinion, and keeps the teacher's order.
func (q Question) Mixed() Body {
	b := q.Body
	id := func(c Choice) string { return c.ID }
	switch {
	case q.Type == Match:
		b.Right = mix.Seeded(b.Right, q.ID, nil, id)
	case q.Type == Drag && len(b.Zones) == 0:
		b.Options = mix.Seeded(b.Options, q.ID, q.Key.Order, id)
	case q.Type == Drag:
		b.Options = mix.Seeded(b.Options, q.ID, nil, id)
	}
	return b
}

func name(cs []Choice, id string) string {
	for _, c := range cs {
		if c.ID == id {
			return c.Text
		}
	}
	return id
}

// Describe renders an answer as text, for exports and for the AI.
func (q Question) Describe(a Answer) string {
	b := q.Body
	join := func(m map[string]string, left, right []Choice) string {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var parts []string
		for _, k := range keys {
			l, r := k, m[k]
			if left != nil {
				l = name(left, k)
			}
			if right != nil {
				r = name(right, m[k])
			}
			parts = append(parts, l+" → "+r)
		}
		return strings.Join(parts, "; ")
	}
	switch q.Type {
	case Single, Multi:
		var parts []string
		for _, id := range a.Selected {
			parts = append(parts, name(b.Options, id))
		}
		return strings.Join(parts, "; ")
	case Match:
		return join(a.Pairs, b.Left, b.Right)
	case BlankOpt:
		return join(a.Blanks, nil, b.Options)
	case BlankText:
		return join(a.Blanks, nil, nil)
	case Drag:
		if len(b.Zones) == 0 {
			var parts []string
			for _, id := range a.Order {
				parts = append(parts, name(b.Options, id))
			}
			return strings.Join(parts, " > ")
		}
		return join(a.Pairs, b.Options, b.Zones)
	case Essay, ShortText, Code:
		if a.Text != nil {
			return *a.Text
		}
	case WordCloud:
		return strings.Join(a.Words, "; ")
	case Number, Slider, Rating:
		if a.Number != nil {
			return strconv.FormatFloat(*a.Number, 'f', -1, 64)
		}
	case Date:
		return a.Date
	case Time:
		return a.Time
	case Likert:
		labels := map[string]string{}
		for k, v := range a.Rows {
			n, _ := strconv.Atoi(v)
			if n >= 1 && n <= len(b.Scale) {
				labels[k] = b.Scale[n-1]
			}
		}
		return join(labels, b.Rows, nil)
	case Matrix:
		switch b.Mode {
		case "multi":
			m := map[string]string{}
			for row, cols := range a.Multi {
				var names []string
				for _, c := range cols {
					names = append(names, name(b.Columns, c))
				}
				m[row] = strings.Join(names, ", ")
			}
			return join(m, b.Rows, nil)
		case "text":
			m := map[string]string{}
			for k, v := range a.Cells {
				row, col, _ := strings.Cut(k, "|")
				m[name(b.Rows, row)+" / "+name(b.Columns, col)] = v
			}
			return join(m, nil, nil)
		}
		return join(a.Rows, b.Rows, b.Columns)
	case File, Audio, Video:
		if a.File != nil {
			return a.File.Name
		}
	}
	return ""
}
