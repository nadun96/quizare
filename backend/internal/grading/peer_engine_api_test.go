package grading_test

import (
	"context"
	"testing"

	"github.com/nadun96/quizplatform/internal/grading"
)

// D-207: a presentation task's peer review (D-174) is a work round of the
// peer engine. Its id is the task's, so report items keep matching; each
// review is an allocation with marks; an excluded mark doesn't count.
func TestPeerOnEngine(t *testing.T) {
	f := newReportFx(t)
	amaya, chen, dev := f.student(t), f.student(t), f.student(t)
	f.classGroup(t, "Lions", amaya)
	lions := f.groupID(t, "Lions")
	var task grading.PresTask
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/presentation-tasks", map[string]any{"title": "Talks"}, 201, &task)
	peerURL := "/api/teacher/presentation-tasks/" + task.ID + "/peer-review"
	f.teacher.Call("PUT", peerURL, map[string]any{"criteria": []map[string]any{{"id": "c", "name": "Clarity", "max": 10}}, "combine": "average", "release": "immediate"}, 200, nil)

	var x grading.GroupPres
	amaya.Call("POST", "/api/my/presentation-tasks/"+task.ID+"/presentations", map[string]any{"group_id": lions, "file_name": "talk.pdf", "slides": 1}, 201, &x)
	putPresSlide(t, amaya, x.ID, 1, 204)
	amaya.Call("POST", "/api/my/group-presentations/"+x.ID+"/finish", nil, 200, nil)
	f.teacher.Call("POST", "/api/teacher/group-presentations/"+x.ID+"/show", nil, 204, nil)
	review := "/api/my/group-presentations/" + x.ID + "/peer-review"
	chen.Call("PUT", review, map[string]any{"scores": map[string]float64{"c": 8}}, 204, nil)
	dev.Call("PUT", review, map[string]any{"scores": map[string]float64{"c": 2}}, 204, nil)

	ctx := context.Background()
	var kind, form string
	if err := f.e.Pool.QueryRow(ctx, `SELECT kind, form FROM grading.peer_rounds WHERE id = $1`, task.ID).Scan(&kind, &form); err != nil || kind != "presentation" || form != "work" {
		t.Fatalf("round: %s %s %v", kind, form, err)
	}
	var marks int
	if err := f.e.Pool.QueryRow(ctx, `SELECT count(*) FROM grading.peer_marks m JOIN grading.peer_allocations a ON a.id = m.allocation_id
		WHERE a.round_id = $1 AND a.target_kind = 'submission' AND a.target_id = $2`, task.ID, x.ID).Scan(&marks); err != nil || marks != 2 {
		t.Fatalf("marks = %d %v", marks, err)
	}

	// The teacher finds Dev's 2 unfair: only Chen's 8 counts.
	if _, err := f.e.Pool.Exec(ctx, `UPDATE grading.peer_marks m SET excluded = true FROM grading.peer_allocations a
		WHERE a.id = m.allocation_id AND a.reviewer_id = $1`, dev.User.ID); err != nil {
		t.Fatal(err)
	}
	var out struct{ Results []grading.PeerResult }
	f.teacher.Call("GET", peerURL, nil, 200, &out)
	if r := out.Results[0]; r.Count != 1 || r.Mark != 8 {
		t.Fatalf("teacher sees %+v", r)
	}
	var mine grading.MyPeer
	amaya.Call("GET", "/api/my/presentation-tasks/"+task.ID+"/peer-review", nil, 200, &mine)
	if r := mine.Mine[0]; len(r.Reviews) != 1 || r.Mark != 8 {
		t.Fatalf("Amaya sees %+v", r)
	}
	var rep grading.ClassReport
	f.teacher.Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/class-report", nil, 200, &rep)
	for _, s := range rep.Students {
		if s.UserID == amaya.User.ID {
			if m := s.Marks["peer:"+task.ID]; m.Pct != 80 {
				t.Fatalf("report: %+v", m)
			}
		}
	}
}

// Rounds and reviews go when what they are about is deleted.
func TestPeerForgets(t *testing.T) {
	f := newReportFx(t)
	amaya, chen := f.student(t), f.student(t)
	f.classGroup(t, "Lions", amaya)
	lions := f.groupID(t, "Lions")
	var task grading.PresTask
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/presentation-tasks", map[string]any{"title": "Talks"}, 201, &task)
	f.teacher.Call("PUT", "/api/teacher/presentation-tasks/"+task.ID+"/peer-review", map[string]any{"criteria": []map[string]any{{"id": "c", "name": "Clarity", "max": 10}}, "combine": "average", "release": "immediate"}, 200, nil)
	var x grading.GroupPres
	amaya.Call("POST", "/api/my/presentation-tasks/"+task.ID+"/presentations", map[string]any{"group_id": lions, "file_name": "talk.pdf", "slides": 1}, 201, &x)
	putPresSlide(t, amaya, x.ID, 1, 204)
	amaya.Call("POST", "/api/my/group-presentations/"+x.ID+"/finish", nil, 200, nil)
	f.teacher.Call("POST", "/api/teacher/group-presentations/"+x.ID+"/show", nil, 204, nil)
	chen.Call("PUT", "/api/my/group-presentations/"+x.ID+"/peer-review", map[string]any{"scores": map[string]float64{"c": 8}}, 204, nil)

	ctx := context.Background()
	count := func(q string) int {
		var n int
		if err := f.e.Pool.QueryRow(ctx, q, task.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := f.e.Pool.Exec(ctx, `DELETE FROM grading.pres_submissions WHERE id = $1`, x.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT count(*) FROM grading.peer_allocations WHERE round_id = $1`); n != 0 {
		t.Fatalf("allocations left: %d", n)
	}
	f.teacher.Call("DELETE", "/api/teacher/presentation-tasks/"+task.ID, nil, 204, nil)
	if n := count(`SELECT count(*) FROM grading.peer_rounds WHERE id = $1`); n != 0 {
		t.Fatalf("rounds left: %d", n)
	}
}
