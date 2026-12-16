package poll_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/poll"
)

// D-178: a scored ranking isn't shown solved, an opinion keeps the teacher's
// order, and a key may leave items unscored, as the editor offers.
func TestDragAndMatchInPolls(t *testing.T) {
	items := func(p string, xs ...string) []map[string]string {
		var out []map[string]string
		for i, x := range xs {
			out = append(out, map[string]string{"id": p + string(rune('1'+i)), "text": x})
		}
		return out
	}
	st := settings("anonymous", "self", "after_answer")
	st["scoring"] = true
	body := map[string]any{"options": items("o", "A", "B", "C")}
	f := setup(t, st,
		map[string]any{"type": "DRAG", "text": "In order", "body": body, "key": map[string]any{"order": []string{"o1", "o2", "o3"}}, "points": 90},
		map[string]any{"type": "DRAG", "text": "Your favourites", "body": body},
		map[string]any{"type": "MATCH", "text": "Pairs", "body": map[string]any{"left": items("l", "France", "Japan"), "right": items("r", "Paris", "Tokyo")}, "key": map[string]any{"pairs": map[string]string{"l1": "r1"}}, "points": 100},
		map[string]any{"type": "DRAG", "text": "Boxes", "body": map[string]any{"options": items("o", "Cat", "Fern"), "zones": items("z", "Animal", "Plant")}, "key": map[string]any{"pairs": map[string]string{"o1": "z1"}}, "points": 100})
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/questions", map[string]any{"type": "MATCH", "text": "None", "body": map[string]any{"left": items("l", "a", "b"), "right": items("r", "c", "d")}, "key": map[string]any{"pairs": map[string]string{}}}, 422, nil)

	a := f.anon(t)
	ids := func(q poll.Question) string {
		s := ""
		for _, c := range q.Body.Options {
			s += c.ID
		}
		return s
	}
	v := f.view(a)
	if got := ids(v.Questions[0]); got == "o1o2o3" || len(got) != 6 || got != ids(f.view(a).Questions[0]) {
		t.Fatalf("scored ranking shown as %s", got)
	}
	if got := ids(v.Questions[1]); got != "o1o2o3" {
		t.Fatalf("opinion shown as %s", got)
	}
	if v.Questions[0].Key != nil {
		t.Fatal("key sent")
	}
	// The teacher still sees the question as written.
	var p poll.Poll
	f.teacher.Call("GET", "/api/teacher/polls/"+f.poll.ID, nil, 200, &p)
	if got := ids(p.Questions[0]); got != "o1o2o3" {
		t.Fatalf("teacher sees %s", got)
	}
	// A right answer on the part that's scored earns every point.
	f.answer(a, f.qs[2], map[string]any{"pairs": map[string]string{"l1": "r1", "l2": "r1"}}, 200)
	f.answer(a, f.qs[3], map[string]any{"pairs": map[string]string{"o1": "z1"}}, 200)
	f.answer(a, f.qs[0], map[string]any{"order": []string{"o1", "o2", "o3"}}, 200)
	var score float64
	if err := f.e.Pool.QueryRow(t.Context(), `SELECT sum(score)::float8 FROM poll.responses WHERE poll_id = $1`, f.poll.ID).Scan(&score); err != nil || score != 290 {
		t.Fatalf("score %v %v", score, err)
	}
}
