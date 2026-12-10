package grading_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/grading"
)

// D-172: a course's assessments, every kind in one list.
func TestCourseAssessments(t *testing.T) {
	f := newReportFx(t)
	f.quiz(t, "Cells quiz")
	f.teacher.Call("POST", "/api/teacher/polls", map[string]any{"title": "Check-in", "classroom_id": f.class.ID}, 201, nil)
	f.teacher.Call("POST", "/api/teacher/meetings", map[string]any{"title": "Office hours", "classroom_id": f.class.ID}, 201, nil)
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/offline-assignments", map[string]any{"title": "Lab", "max_marks": 10}, 201, nil)
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/presentations", map[string]any{"title": "Cell slides"}, 201, nil)
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/presentation-tasks", map[string]any{"title": "Group talks"}, 201, nil)
	f.e.NewUser(auth.RoleTeacher).Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/assessments", nil, 404, nil)
	var out struct{ Assessments []grading.Assessment }
	f.teacher.Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/assessments", nil, 200, &out)
	kinds := map[string]string{}
	for _, a := range out.Assessments {
		kinds[a.Kind] = a.Title
	}
	for k, title := range map[string]string{"quiz": "Cells quiz", "poll": "Check-in", "meeting": "Office hours", "offline": "Lab", "reading": "Cell slides", "presentation": "Group talks"} {
		if kinds[k] != title {
			t.Fatalf("%s: got %q in %+v", k, kinds[k], out.Assessments)
		}
	}
}
