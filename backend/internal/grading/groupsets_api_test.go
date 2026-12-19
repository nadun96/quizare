package grading_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/grading"
)

// D-187: an assessment marked by the groups made for it, not the course's own.
func TestAssessmentWithItsOwnGroups(t *testing.T) {
	f := newReportFx(t)
	amaya, ben := f.student(t), f.student(t)
	f.classGroup(t, "Lions", amaya)
	lions := f.groupID(t, "Lions")
	var set content.GroupSet
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/group-sets", map[string]any{"name": "Poster", "count": 2, "forming": "random", "leaders": "random"}, 201, &set)
	p1 := f.groupID(t, "Poster 1")

	// Offline work.
	offline := "/api/teacher/topics/" + f.topic.ID + "/offline-assignments"
	body := map[string]any{"title": "Poster", "max_marks": 10, "mode": "group", "group_set_id": lions}
	f.teacher.Call("POST", offline, body, 422, nil) // a group, not a set
	body["group_set_id"] = set.ID
	var o grading.Offline
	f.teacher.Call("POST", offline, body, 201, &o)
	var sh grading.OfflineSheet
	marks := "/api/teacher/offline-assignments/" + o.ID
	f.teacher.Call("GET", marks, nil, 200, &sh)
	if len(sh.Groups) != 2 || sh.Groups[0].ID != p1 || len(studentOf(sh, amaya.User.ID).Groups) != 1 {
		t.Fatalf("sheet's groups = %+v", sh.Groups)
	}
	f.teacher.Call("PUT", marks+"/marks", map[string]any{"groups": []map[string]any{{"group_id": lions, "score": 5}}}, 422, nil)
	f.teacher.Call("PUT", marks+"/marks", map[string]any{"groups": []map[string]any{{"group_id": p1, "score": 8}}}, 200, &sh)
	scored := 0
	for _, st := range sh.Students {
		if st.Score != nil && *st.Score == 8 {
			scored++
		}
	}
	if scored != 1 {
		t.Fatalf("%d students have the group's mark, want 1", scored)
	}
	body["group_set_id"] = nil // marks are in already
	f.teacher.Call("PUT", marks, body, 422, nil)

	// A set in use stays.
	f.teacher.Call("DELETE", "/api/teacher/group-sets/"+set.ID, nil, 409, nil)

	// A presentation: only the set's groups present it.
	var task grading.PresTask
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/presentation-tasks", map[string]any{"title": "Talk", "out_of": 10, "group_set_id": set.ID}, 201, &task)
	if task.Groups != 2 || task.GroupSetID == nil {
		t.Fatalf("task = %+v", task)
	}
	mine := myTask(t, amaya, f.class.ID, task.ID)
	if len(mine.MyGroups) != 1 || mine.MyGroups[0].ID == lions {
		t.Fatalf("my groups for it = %+v", mine.MyGroups)
	}
	start := "/api/my/presentation-tasks/" + task.ID + "/presentations"
	amaya.Call("POST", start, map[string]any{"group_id": lions, "file_name": "a.pdf", "slides": 1}, 403, nil)
	amaya.Call("POST", start, map[string]any{"group_id": mine.MyGroups[0].ID, "file_name": "a.pdf", "slides": 1}, 201, nil)
	f.teacher.Call("PUT", "/api/teacher/presentation-tasks/"+task.ID, map[string]any{"title": "Talk", "out_of": 10}, 422, nil)

	// Without a set, it's the course's own groups, as before.
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/presentation-tasks", map[string]any{"title": "Other", "out_of": 10}, 201, &task)
	if task.Groups != 1 || len(myTask(t, ben, f.class.ID, task.ID).MyGroups) != 0 {
		t.Fatalf("the course's groups = %+v", task)
	}

	// Deleting the course takes it all.
	f.teacher.Call("DELETE", "/api/teacher/classrooms/"+f.class.ID+"?confirm="+f.class.Name, nil, 204, nil)
}
