package grading_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/grading"
)

// D-175: a share of an assessment's mark for taking part: none by default;
// set, every student who took part gets it, the rest by their score.
func TestParticipationMarks(t *testing.T) {
	f := newReportFx(t)
	amaya, ben := f.student(t), f.student(t)
	var o grading.Offline
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/offline-assignments", map[string]any{"title": "Lab", "max_marks": 10}, 201, &o)
	f.teacher.Call("PUT", "/api/teacher/offline-assignments/"+o.ID+"/marks", grading.MarksInput{Students: []grading.MarkInput{{UserID: amaya.User.ID, Score: ptr(0)}}}, 200, nil)
	url := "/api/teacher/classrooms/" + f.class.ID + "/class-report"
	pct := func() map[string]float64 {
		t.Helper()
		var r grading.ClassReport
		f.teacher.Call("GET", url, nil, 200, &r)
		out := map[string]float64{}
		for _, s := range r.Students {
			if m, ok := s.Marks["offline:"+o.ID]; ok {
				out[s.UserID] = m.Pct
			}
		}
		return out
	}
	if p := pct(); p[amaya.User.ID] != 0 {
		t.Fatalf("by default: %v", p)
	}
	var rep grading.ClassReport
	f.teacher.Call("GET", url, nil, 200, &rep)
	f.teacher.Call("PUT", url, setupFor(rep, func(x *grading.ReportItemInput) { x.Participation = 120 }), 422, nil)
	f.teacher.Call("PUT", url, setupFor(rep, func(x *grading.ReportItemInput) { x.Participation = 40 }), 200, nil)
	p := pct()
	if p[amaya.User.ID] != 40 {
		t.Fatalf("Amaya took part with 0: %v", p)
	}
	if _, ok := p[ben.User.ID]; ok {
		t.Fatalf("Ben didn't take part: %v", p)
	}
}
