package grading_test

import (
	"context"
	"testing"
	"time"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/grading"
	"github.com/nadun96/quizplatform/internal/live"
	"github.com/nadun96/quizplatform/internal/quiz"
)

// sessionOf runs one session of the quiz that every student listed takes and
// submits, answering the first option to each of its two questions.
func (f *reportFx) sessionOf(t *testing.T, quizID string, students ...*apptest.Client) string {
	t.Helper()
	var sess live.Session
	f.teacher.Call("POST", "/api/teacher/quizzes/"+quizID+"/sessions", map[string]any{}, 201, &sess)
	states := make([]live.StudentState, len(students))
	ids := make([]string, len(students))
	for i, s := range students {
		s.Call("POST", "/api/join/sessions/"+sess.JoinCode, map[string]string{}, 200, &states[i])
		ids[i] = states[i].AttemptID
	}
	f.teacher.Call("POST", "/api/teacher/sessions/"+sess.ID+"/admit", map[string]any{"attempt_ids": ids}, 200, nil)
	f.teacher.Call("POST", "/api/teacher/sessions/"+sess.ID+"/start", map[string]any{"attempt_ids": ids}, 200, nil)
	for i, s := range students {
		st := states[i]
		s.Call("POST", "/api/attempts/"+st.AttemptID+"/start", nil, 200, &st)
		s.Call("PUT", "/api/attempts/"+st.AttemptID+"/answers/"+st.Question.ID, map[string]any{"response": quiz.Response{Selected: []string{"o1"}}, "seq": 1}, 200, nil)
		s.Call("POST", "/api/attempts/"+st.AttemptID+"/advance", map[string]string{"question_id": st.Question.ID}, 200, &st)
		s.Call("PUT", "/api/attempts/"+st.AttemptID+"/answers/"+st.Question.ID, map[string]any{"response": quiz.Response{Selected: []string{"o1"}}, "seq": 2}, 200, nil)
		s.Call("POST", "/api/attempts/"+st.AttemptID+"/submit", nil, 200, nil)
	}
	f.evaluate(t)
	return sess.ID
}

type roundView struct {
	Round     grading.Round
	Targets   []grading.RoundTarget
	Reviewers []grading.RoundReviewer
}

// D-207: a teacher sets a work round on a quiz session; once it opens the
// work is shared out, two each, never one's own; sharing out again keeps
// reviews already given; a review can be left out.
func TestPeerRoundTeacher(t *testing.T) {
	f := newReportFx(t)
	ana, ben, cai, dee := f.student(t), f.student(t), f.student(t), f.student(t)
	quizID := f.quiz(t, "Essay")
	sess := f.sessionOf(t, quizID, ana, ben, cai)
	url := "/api/teacher/peer-review/session/" + sess

	var v roundView
	f.teacher.Call("GET", url, nil, 200, &v)
	if v.Round.ID != "" || len(v.Targets) != 3 || v.Targets[0].Label == "" {
		t.Fatalf("before: %+v", v)
	}
	other := f.e.NewUser(auth.RoleTeacher)
	other.Call("GET", url, nil, 404, nil)
	f.teacher.Call("GET", "/api/teacher/peer-review/presentation/"+sess, nil, 404, nil)
	f.teacher.Call("GET", "/api/teacher/peer-review/bogus/"+sess, nil, 404, nil)

	crit := []map[string]any{{"id": "q", "name": "Quality", "max": 10}}
	now := time.Now()
	base := func(change map[string]any) map[string]any {
		in := map[string]any{"criteria": crit, "combine": "average", "release": "closed", "counts": "separate", "reviews_each": 2, "reviewers": "takers",
			"opens_at": now.Add(time.Hour), "closes_at": now.Add(2 * time.Hour), "per_criterion": true, "show_comments": true}
		for k, x := range change {
			in[k] = x
		}
		return in
	}
	f.teacher.Call("PUT", url, base(map[string]any{"criteria": []map[string]any{{"name": "", "max": 5}}}), 422, nil)
	f.teacher.Call("PUT", url, base(map[string]any{"counts": "blend"}), 422, nil)
	f.teacher.Call("PUT", url, base(map[string]any{"reviews_each": 21}), 422, nil)
	f.teacher.Call("PUT", url, base(map[string]any{"reviewers": "anyone"}), 422, nil)
	f.teacher.Call("PUT", url, base(map[string]any{"release": "presented"}), 422, nil)
	f.teacher.Call("PUT", url, base(map[string]any{"closes_at": now.Add(-time.Hour)}), 422, nil)
	f.teacher.Call("PUT", url, base(map[string]any{"closes_at": nil}), 422, nil) // shown at the close, which never comes
	var r grading.Round
	f.teacher.Call("PUT", url, base(nil), 200, &r)
	if r.ID == "" || r.ReviewsEach != 2 || r.Counts != "separate" || r.Title != "Essay" {
		t.Fatalf("saved %+v", r)
	}

	// Not open yet: nothing shared out.
	v = roundView{}
	f.teacher.Call("GET", url, nil, 200, &v)
	if v.Round.AllocatedAt != nil {
		t.Fatalf("shared out early: %+v", v.Round)
	}

	// Open: two each among the three who took it; Dee didn't.
	f.teacher.Call("PUT", url, base(map[string]any{"opens_at": now.Add(-time.Hour)}), 200, nil)
	v = roundView{}
	f.teacher.Call("GET", url, nil, 200, &v)
	if v.Round.AllocatedAt == nil || len(v.Reviewers) != 3 {
		t.Fatalf("open: %+v", v)
	}
	for _, rv := range v.Reviewers {
		if rv.Owed != 2 || rv.Done != 0 || rv.ID == dee.User.ID {
			t.Fatalf("reviewer %+v", rv)
		}
	}

	// Ana gives one review; sharing out again keeps it.
	ctx := context.Background()
	var alloc string
	if err := f.e.Pool.QueryRow(ctx, `SELECT id::text FROM grading.peer_allocations WHERE round_id = $1 AND reviewer_id = $2 LIMIT 1`, r.ID, ana.User.ID).Scan(&alloc); err != nil {
		t.Fatal(err)
	}
	if _, err := f.e.Pool.Exec(ctx, `INSERT INTO grading.peer_marks (allocation_id, scores, total) VALUES ($1, '{"q": 7}', 7)`, alloc); err != nil {
		t.Fatal(err)
	}
	f.teacher.Call("PUT", url, base(map[string]any{"opens_at": now.Add(-time.Hour), "reviewers": "course"}), 200, nil)
	f.teacher.Call("POST", url+"/allocate", nil, 200, &v)
	var kept int
	f.e.Pool.QueryRow(ctx, `SELECT count(*) FROM grading.peer_allocations WHERE id = $1`, alloc).Scan(&kept)
	if kept != 1 || len(v.Reviewers) != 4 {
		t.Fatalf("again: kept %d, %+v", kept, v.Reviewers)
	}
	for _, rv := range v.Reviewers {
		if rv.ID == ana.User.ID && (rv.Done != 1 || rv.Owed != 2) {
			t.Fatalf("Ana %+v", rv)
		}
	}
	found := false
	for _, tg := range v.Targets {
		for _, rw := range tg.Reviews {
			if rw.ID == alloc {
				found = rw.Reviewer != "" && tg.Count == 1 && tg.Mark == 7
			}
		}
	}
	if !found {
		t.Fatalf("review not shown: %+v", v.Targets)
	}

	// Left out: it no longer counts.
	other.Call("PUT", "/api/teacher/peer-marks/"+alloc+"/excluded", map[string]any{"excluded": true}, 404, nil)
	f.teacher.Call("PUT", "/api/teacher/peer-marks/"+alloc+"/excluded", map[string]any{"excluded": true}, 204, nil)
	v = roundView{}
	f.teacher.Call("GET", url, nil, 200, &v)
	for _, tg := range v.Targets {
		for _, rw := range tg.Reviews {
			if rw.ID == alloc && (!rw.Excluded || tg.Count != 0) {
				t.Fatalf("excluded: %+v", tg)
			}
		}
	}
	_ = ben
	_ = cai
}
