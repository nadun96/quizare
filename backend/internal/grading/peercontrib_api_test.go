package grading_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/grading"
)

func offlinePct(t *testing.T, f *reportFx, id string) map[string]float64 {
	t.Helper()
	var rep grading.ClassReport
	f.teacher.Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/class-report", nil, 200, &rep)
	out := map[string]float64{}
	for _, s := range rep.Students {
		if m, ok := s.Marks["offline:"+id]; ok {
			out[s.UserID] = m.Pct
		}
	}
	return out
}

type contribView struct {
	Round struct {
		Form string
	}
	ToReview []struct {
		TargetID string `json:"target_id"`
		Label    string
	} `json:"to_review"`
}

// D-209: members rate each other's part in their group's work. Blended, a
// member's share of the group mark is scaled by their rating over the
// group's, held within 0.5 to 1.5 and never above the most marks.
func TestPeerContribution(t *testing.T) {
	f := newReportFx(t)
	amaya, ben, cy, chen := f.student(t), f.student(t), f.student(t), f.student(t)
	f.classGroup(t, "Lions", amaya, ben, cy)
	f.classGroup(t, "Tigers", chen)
	lions := f.groupID(t, "Lions")
	var o grading.Offline
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/offline-assignments", map[string]any{"title": "Project", "max_marks": 50, "mode": "group"}, 201, &o)
	score := 40.0
	f.teacher.Call("PUT", "/api/teacher/offline-assignments/"+o.ID+"/marks", grading.MarksInput{Groups: []grading.GroupMarkInput{{GroupID: lions, Score: &score}}}, 200, nil)

	url := "/api/teacher/peer-review/offline/" + o.ID + "?form=contribution"
	in := map[string]any{"criteria": []map[string]any{{"id": "c", "name": "Contribution", "max": 5}}, "combine": "average", "release": "immediate",
		"counts": "blend", "reviewers": "takers"}
	var r grading.Round
	f.teacher.Call("PUT", url, in, 200, &r)
	if r.Form != "contribution" || r.FactorMin != 0.5 || r.FactorMax != 1.5 || r.SelfRating {
		t.Fatalf("round %+v", r)
	}
	f.teacher.Call("PUT", "/api/teacher/peer-review/offline/"+o.ID+"?form=contribution", map[string]any{"criteria": in["criteria"], "combine": "average", "release": "immediate",
		"counts": "blend", "reviewers": "takers", "factor_min": 2, "factor_max": 1}, 422, nil)

	ids := map[string]string{}
	var v contribView
	amaya.Call("GET", "/api/my/peer-rounds/"+r.ID, nil, 200, &v)
	if len(v.ToReview) != 2 {
		t.Fatalf("Amaya rates %+v", v)
	}
	if v.Round.Form != "contribution" {
		t.Fatalf("form %q", v.Round.Form)
	}
	// The teacher's progress: each member owes a rating of each other member.
	var tv struct {
		Reviewers []struct {
			ID   string
			Owed int
		}
	}
	f.teacher.Call("GET", url, nil, 200, &tv)
	owed := map[string]int{}
	for _, x := range tv.Reviewers {
		owed[x.ID] = x.Owed
	}
	if owed[amaya.User.ID] != 2 || owed[chen.User.ID] != 0 {
		t.Fatalf("owed %v", owed)
	}
	for _, x := range v.ToReview {
		ids[x.Label] = x.TargetID
	}
	if ids[ben.User.Name] != ben.User.ID || ids[cy.User.Name] != cy.User.ID {
		t.Fatalf("labels %+v", ids)
	}
	v = contribView{}
	chen.Call("GET", "/api/my/peer-rounds/"+r.ID, nil, 200, &v)
	if len(v.ToReview) != 0 {
		t.Fatalf("Chen rates %+v", v)
	}
	rate := func(who interface {
		Call(string, string, any, int, any)
	}, whom string, n float64, want int) {
		who.Call("PUT", "/api/my/peer-rounds/"+r.ID+"/targets/"+whom, map[string]any{"scores": map[string]float64{"c": n}}, want, nil)
	}
	rate(amaya, chen.User.ID, 5, 404)
	rate(amaya, amaya.User.ID, 5, 403)
	rate(amaya, ben.User.ID, 5, 204)
	rate(amaya, cy.User.ID, 1, 204)
	rate(ben, amaya.User.ID, 3, 204)
	rate(ben, cy.User.ID, 1, 204)
	rate(cy, amaya.User.ID, 3, 204)
	rate(cy, ben.User.ID, 5, 204)

	// Ratings 3, 5 and 1 (group 3): factors 1, 1.67 held to 1.5, 0.33 held to 0.5; the group has 80%.
	got := offlinePct(t, f, o.ID)
	if got[amaya.User.ID] != 80 || got[ben.User.ID] != 100 || got[cy.User.ID] != 40 {
		t.Fatalf("blended %v", got)
	}
	// Feedback only: everyone has the group's mark.
	in["counts"] = "feedback"
	f.teacher.Call("PUT", url, in, 200, nil)
	if got := offlinePct(t, f, o.ID); got[cy.User.ID] != 80 {
		t.Fatalf("feedback %v", got)
	}
}

// D-209: a blended work review: the counted mark is (1 − w) × the teacher's
// mark + w × the peer mark.
func TestPeerBlend(t *testing.T) {
	f := newReportFx(t)
	ana, ben := f.student(t), f.student(t)
	var o grading.Offline
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/offline-assignments", map[string]any{"title": "Essay", "max_marks": 10}, 201, &o)
	six, eight := 6.0, 8.0
	f.teacher.Call("PUT", "/api/teacher/offline-assignments/"+o.ID+"/marks", grading.MarksInput{Students: []grading.MarkInput{{UserID: ana.User.ID, Score: &six}, {UserID: ben.User.ID, Score: &eight}}}, 200, nil)
	url := "/api/teacher/peer-review/offline/" + o.ID
	in := map[string]any{"criteria": []map[string]any{{"id": "q", "name": "Quality", "max": 10}}, "combine": "average", "release": "immediate",
		"counts": "blend", "blend_weight": 0, "reviews_each": 0, "reviewers": "takers"}
	f.teacher.Call("PUT", url, in, 422, nil)
	in["blend_weight"] = 0.5
	var r grading.Round
	f.teacher.Call("PUT", url, in, 200, &r)
	ana.Call("PUT", "/api/my/peer-rounds/"+r.ID+"/targets/"+ben.User.ID, map[string]any{"scores": map[string]float64{"q": 10}}, 204, nil)
	ben.Call("PUT", "/api/my/peer-rounds/"+r.ID+"/targets/"+ana.User.ID, map[string]any{"scores": map[string]float64{"q": 4}}, 204, nil)
	got := offlinePct(t, f, o.ID)
	if got[ana.User.ID] != 50 || got[ben.User.ID] != 90 {
		t.Fatalf("blended %v", got)
	}
}

// D-209: a group presentation task's members rate each other; its work
// review stays on D-174's own routes.
func TestPeerContributionPresentation(t *testing.T) {
	f := newReportFx(t)
	amaya, ben := f.student(t), f.student(t)
	f.classGroup(t, "Lions", amaya, ben)
	var task grading.PresTask
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/presentation-tasks", map[string]any{"title": "Talks", "out_of": 10}, 201, &task)
	url := "/api/teacher/peer-review/presentation/" + task.ID
	f.teacher.Call("GET", url+"?form=work", nil, 404, nil)
	var v struct {
		Round   grading.Round
		Targets []struct{ Label string }
	}
	f.teacher.Call("GET", url+"?form=contribution", nil, 200, &v)
	if v.Round.Form != "contribution" || len(v.Round.Criteria) != 1 || len(v.Targets) != 2 {
		t.Fatalf("view %+v", v)
	}
	var r grading.Round
	f.teacher.Call("PUT", url+"?form=contribution", map[string]any{"criteria": v.Round.Criteria, "combine": "average", "release": "immediate", "counts": "feedback", "reviewers": "takers"}, 200, &r)
	amaya.Call("PUT", "/api/my/peer-rounds/"+r.ID+"/targets/"+ben.User.ID, map[string]any{"scores": map[string]float64{v.Round.Criteria[0].ID: 4}}, 204, nil)
}
