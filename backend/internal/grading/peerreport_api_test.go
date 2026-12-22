package grading_test

import (
	"testing"
	"time"

	"github.com/nadun96/quizplatform/internal/dashboard"
	"github.com/nadun96/quizplatform/internal/grading"
)

// D-207: a group offline assignment's work round. Each student reviews the
// other group; the course To do lists what's owed until it's done; counted
// on its own, every member gets the group's peer mark in Results; as
// feedback only, nobody does.
func TestPeerResultsAndToDo(t *testing.T) {
	f := newReportFx(t)
	amaya, ben, chen := f.student(t), f.student(t), f.student(t)
	f.classGroup(t, "Lions", amaya, ben)
	f.classGroup(t, "Tigers", chen)
	var o grading.Offline
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/offline-assignments", map[string]any{"title": "Project", "max_marks": 50, "mode": "group"}, 201, &o)
	url := "/api/teacher/peer-review/offline/" + o.ID
	in := map[string]any{"criteria": []map[string]any{{"id": "q", "name": "Quality", "max": 10}}, "combine": "average", "release": "immediate",
		"counts": "feedback", "reviews_each": 0, "reviewers": "takers", "closes_at": time.Now().Add(30 * time.Hour)}
	var r grading.Round
	f.teacher.Call("PUT", url, in, 200, &r)

	owed := func(who interface {
		Call(string, string, any, int, any)
	}) []dashboard.Item {
		var w dashboard.ClassroomWork
		who.Call("GET", "/api/my/classrooms/"+f.class.ID+"/work", nil, 200, &w)
		var out []dashboard.Item
		for _, it := range w.Due {
			if it.Kind == "peer_review" && it.ID == r.ID {
				out = append(out, it)
			}
		}
		return out
	}
	if l := owed(chen); len(l) != 1 || l[0].Detail != "Review 1 classmate's work" || l[0].Href != "/my/peer/"+r.ID || l[0].Status != "due_soon" {
		t.Fatalf("Chen's to do: %+v", l)
	}
	var list struct{ Items []dashboard.Item }
	chen.Call("GET", "/api/my/dashboard/upcoming?size=50", nil, 200, &list)
	found := false
	for _, it := range list.Items {
		found = found || it.ID == r.ID
	}
	if !found {
		t.Fatalf("not on the dashboard: %+v", list)
	}

	// Each reviews the other group (named: it's work seen in class).
	var mine struct {
		ToReview []struct {
			TargetID string `json:"target_id"`
			Label    string
		} `json:"to_review"`
	}
	chen.Call("GET", "/api/my/peer-rounds/"+r.ID, nil, 200, &mine)
	if len(mine.ToReview) != 1 || mine.ToReview[0].Label != "Lions" {
		t.Fatalf("Chen reviews %+v", mine)
	}
	lions := mine.ToReview[0].TargetID
	amaya.Call("PUT", "/api/my/peer-rounds/"+r.ID+"/targets/"+lions, map[string]any{"scores": map[string]float64{"q": 9}}, 403, nil)
	chen.Call("PUT", "/api/my/peer-rounds/"+r.ID+"/targets/"+lions, map[string]any{"scores": map[string]float64{"q": 7}}, 204, nil)
	if l := owed(chen); len(l) != 0 {
		t.Fatalf("still owed: %+v", l)
	}

	report := func() map[string]float64 {
		var rep grading.ClassReport
		f.teacher.Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/class-report", nil, 200, &rep)
		out := map[string]float64{}
		for _, s := range rep.Students {
			if m, ok := s.Marks["peer:"+r.ID]; ok {
				out[s.UserID] = m.Pct
			}
		}
		return out
	}
	if got := report(); len(got) != 0 {
		t.Fatalf("feedback counted: %v", got)
	}
	in["counts"] = "separate"
	f.teacher.Call("PUT", url, in, 200, nil)
	if got := report(); len(got) != 2 || got[amaya.User.ID] != 70 || got[ben.User.ID] != 70 {
		t.Fatalf("separate: %v", got)
	}
}
