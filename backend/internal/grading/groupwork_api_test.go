package grading_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/dashboard"
	"github.com/nadun96/quizplatform/internal/grading"
)

// D-177: group work in students' to-do lists, and every marked kind in the
// Results tab.
func TestGroupWorkToDoAndResults(t *testing.T) {
	f := newReportFx(t)
	amaya, chen := f.student(t), f.student(t)
	f.classGroup(t, "Lions", amaya)
	f.classGroup(t, "Tigers", chen)
	lions := f.groupID(t, "Lions")
	var task grading.PresTask
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/presentation-tasks", map[string]any{"title": "Talks", "out_of": 10}, 201, &task)
	f.teacher.Call("PUT", "/api/teacher/presentation-tasks/"+task.ID+"/peer-review", map[string]any{"criteria": []map[string]any{{"id": "c", "name": "Clarity", "max": 5}}, "combine": "average", "release": "immediate"}, 200, nil)

	todo := func(c interface {
		Call(string, string, any, int, any)
	}) (live, due []dashboard.Item) {
		var w dashboard.ClassroomWork
		c.Call("GET", "/api/my/classrooms/"+f.class.ID+"/work", nil, 200, &w)
		for _, it := range w.Live {
			if it.Kind == "group_presentation" {
				live = append(live, it)
			}
		}
		for _, it := range w.Due {
			if it.Kind == "group_presentation" || it.Kind == "peer_review" {
				due = append(due, it)
			}
		}
		return
	}
	if _, due := todo(amaya); len(due) != 1 || due[0].Detail != "Upload Lions's slides" {
		t.Fatalf("before uploading: %+v", due)
	}
	var x grading.GroupPres
	amaya.Call("POST", "/api/my/presentation-tasks/"+task.ID+"/presentations", map[string]any{"group_id": lions, "file_name": "a.pdf", "slides": 1}, 201, &x)
	putPresSlide(t, amaya, x.ID, 1, 204)
	amaya.Call("POST", "/api/my/group-presentations/"+x.ID+"/finish", nil, 200, nil)
	if _, due := todo(amaya); len(due) != 0 {
		t.Fatalf("uploaded: %+v", due)
	}
	f.teacher.Call("PUT", "/api/teacher/group-presentations/"+x.ID+"/allowed", map[string]bool{"allowed": true}, 204, nil)
	if _, due := todo(amaya); len(due) != 1 || due[0].Detail != "Lions may present now" {
		t.Fatalf("allowed: %+v", due)
	}
	amaya.Call("POST", "/api/my/group-presentations/"+x.ID+"/present", nil, 200, nil)
	live, due := todo(chen)
	if len(live) != 1 || live[0].Detail != "Lions is presenting" {
		t.Fatalf("Chen's live: %+v", live)
	}
	review := 0
	for _, it := range due {
		if it.Kind == "peer_review" {
			review++
		}
	}
	if review != 1 {
		t.Fatalf("Chen's to review: %+v", due)
	}
	chen.Call("PUT", "/api/my/group-presentations/"+x.ID+"/peer-review", map[string]any{"scores": map[string]float64{"c": 4}}, 204, nil)
	if _, due := todo(chen); len(due) != 1 || due[0].Kind != "group_presentation" { // only his own upload is left
		t.Fatalf("after reviewing: %+v", due)
	}

	// The Results tab has the presentation and its peer review.
	f.teacher.Call("PUT", "/api/teacher/group-presentations/"+x.ID+"/mark", map[string]any{"mark": 8}, 204, nil)
	var g grading.Gradebook
	f.teacher.Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/gradebook", nil, 200, &g)
	kinds := map[string]bool{}
	for _, it := range g.Items {
		kinds[it.Kind] = true
	}
	if !kinds["presentation"] || !kinds["peer"] {
		t.Fatalf("items = %+v", g.Items)
	}
	for _, st := range g.Students {
		if st.UserID == amaya.User.ID && (st.Marks["presentation:"+task.ID].Pct != 80 || st.Marks["peer:"+task.ID].Pct != 80) {
			t.Fatalf("Amaya: %+v", st.Marks)
		}
	}
	f.teacher.Call("PUT", "/api/teacher/classrooms/"+f.class.ID+"/weights", map[string]any{"weights": []map[string]any{{"kind": "peer", "id": task.ID, "weight": 20}}}, 200, nil)
}
