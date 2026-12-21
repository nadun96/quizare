package grading_test

import (
	"strconv"
	"testing"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/grading"
	"github.com/nadun96/quizplatform/internal/poll"
)

// D-195: what a purpose's groups have in each of its group assessments.
func TestGroupStandings(t *testing.T) {
	f := newReportFx(t)
	amaya, ben := f.student(t), f.student(t)
	f.classGroup(t, "Lions", amaya)
	f.classGroup(t, "Tigers", ben)
	lions, tigers := f.groupID(t, "Lions"), f.groupID(t, "Tigers")
	f.teacher.Call("PATCH", "/api/teacher/categories/"+lions, map[string]string{"figure": "🦁"}, 200, nil)
	url := "/api/teacher/classrooms/" + f.class.ID + "/group-standings"
	get := func() grading.Standings {
		t.Helper()
		var v grading.Standings
		f.teacher.Call("GET", url, nil, 200, &v)
		return v
	}
	if v := get(); len(v.Groups) != 2 || v.Groups[0].Name != "Lions" || v.Groups[0].Members != 1 || v.Groups[0].Figure != "🦁" || len(v.Items) != 0 || v.Purpose != "" || v.Classroom == "" {
		t.Fatalf("no assessments yet: %+v", v)
	}

	// A marked assignment, one nobody has marks in, and one for individuals.
	base := "/api/teacher/topics/" + f.topic.ID + "/offline-assignments"
	var poster, x struct{ ID string }
	f.teacher.Call("POST", base, map[string]any{"title": "Poster", "max_marks": 20, "mode": "group"}, 201, &poster)
	f.teacher.Call("POST", base, map[string]any{"title": "Model", "max_marks": 10, "mode": "group"}, 201, &x)
	f.teacher.Call("POST", base, map[string]any{"title": "Essay", "max_marks": 10, "mode": "individual"}, 201, &x)
	f.teacher.Call("PUT", "/api/teacher/offline-assignments/"+poster.ID+"/marks", map[string]any{"groups": []map[string]any{{"group_id": lions, "score": 15}, {"group_id": tigers, "score": 5}}}, 200, nil)

	// A presentation without marks of its own is listed for its peer review only.
	var task grading.PresTask
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/presentation-tasks", map[string]any{"title": "Talks"}, 201, &task)
	f.teacher.Call("PUT", "/api/teacher/presentation-tasks/"+task.ID+"/peer-review", map[string]any{"criteria": []map[string]any{{"name": "Clarity", "max": 5}}, "combine": "average", "release": "presented"}, 200, nil)

	// A live poll in the groups: two questions worth 100 each, one answered.
	var p poll.Poll
	f.teacher.Call("POST", "/api/teacher/polls", map[string]any{"title": "Race", "classroom_id": f.class.ID, "settings": map[string]any{"identity": "identified", "audience": "anyone",
		"pacing": "self", "show_results": "live", "scoring": true, "groups": "categories", "group_acceptance": "all", "group_calc": "average"}}, 201, &p)
	var q poll.Question
	for i := range 2 {
		f.teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/questions", map[string]any{"type": "SINGLE", "text": "Capital " + strconv.Itoa(i), "body": map[string]any{"options": []map[string]any{{"id": "o1", "text": "Rome"}, {"id": "o2", "text": "Paris"}}},
			"key": map[string]any{"correct": []string{"o2"}}}, 201, &q)
	}
	f.teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/status", map[string]string{"status": "open"}, 200, nil)
	f.teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/groups/generate", map[string]any{"from": "categories"}, 200, nil)
	ben.Call("POST", "/api/polls/"+p.JoinCode+"/join", map[string]bool{"identify": true}, 200, nil)
	ben.Call("PUT", "/api/polls/"+p.JoinCode+"/answers/"+q.ID, map[string]any{"value": map[string]any{"selected": []string{"o2"}}}, 200, nil)

	v := get()
	if len(v.Items) != 4 {
		t.Fatalf("items = %+v", v.Items)
	}
	if i := v.Items[0]; i.Kind != "offline" || i.Title != "Poster" || len(i.Marks) != 2 || i.Live {
		t.Fatalf("poster = %+v", i)
	}
	for _, m := range v.Items[0].Marks {
		if m.GroupID == lions && (m.Pct != 75 || m.Max != 20) {
			t.Fatalf("Lions' poster = %+v", m)
		}
	}
	if i := v.Items[2]; i.Kind != "peer" || len(i.Marks) != 0 {
		t.Fatalf("peer = %+v", i)
	}
	if i := v.Items[3]; i.Kind != "poll" || !i.Live || len(i.Marks) != 1 || i.Marks[0].GroupID != tigers || i.Marks[0].Pct != 50 {
		t.Fatalf("poll = %+v", i)
	}

	// Other purposes have their own; other teachers and unknown purposes get nothing.
	var lab struct{ ID string }
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/group-sets", map[string]any{"name": "Lab", "forming": "copy", "copy_of": ""}, 201, &lab)
	f.teacher.Call("GET", url+"?set_id="+lab.ID, nil, 200, &v)
	if v.Purpose != "Lab" || len(v.Groups) != 2 || len(v.Items) != 0 {
		t.Fatalf("lab = %+v", v)
	}
	f.teacher.Call("GET", url+"?set_id="+f.class.ID, nil, 404, nil)
	f.e.NewUser(auth.RoleTeacher).Call("GET", url, nil, 404, nil)
	amaya.Call("GET", url, nil, 403, nil)
}
