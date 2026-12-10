package poll_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/poll"
)

// D-173: each time a poll is open is a run; closing it keeps who took part
// and their answers; running it again starts fresh, and every run keeps its
// report.
func TestPollRuns(t *testing.T) {
	f := setup(t, nil, singleQ)
	a := f.anon(t)
	f.answer(a, f.qs[0], map[string]any{"selected": []string{"o1"}}, 200)

	var runs struct{ Runs []poll.Run }
	f.teacher.Call("GET", "/api/teacher/polls/"+f.poll.ID+"/runs", nil, 200, &runs)
	if len(runs.Runs) != 1 || runs.Runs[0].N != 1 || runs.Runs[0].EndedAt != nil {
		t.Fatalf("while open: %+v", runs.Runs)
	}
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/runs", nil, 409, nil) // close it first
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/status", map[string]string{"status": "closed"}, 200, nil)
	f.teacher.Call("GET", "/api/teacher/polls/"+f.poll.ID+"/runs", nil, 200, &runs)
	first := runs.Runs[0]
	if first.EndedAt == nil || !first.Kept || first.Participants != 1 || first.Answers != 1 {
		t.Fatalf("after closing: %+v", first)
	}
	var rep poll.RunReport
	f.teacher.Call("GET", "/api/teacher/poll-runs/"+first.ID, nil, 200, &rep)
	if len(rep.People) != 1 || len(rep.Questions) != 1 || len(rep.People[0].Answers) != 1 || rep.Title != "Lesson check-in" {
		t.Fatalf("report = %+v", rep)
	}
	other := f.e.NewUser(auth.RoleTeacher)
	other.Call("GET", "/api/teacher/poll-runs/"+first.ID, nil, 404, nil)

	// Run again: a fresh start, the first run kept.
	var p poll.Poll
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/runs", nil, 200, &p)
	if p.Status != "open" || p.Participants != 0 {
		t.Fatalf("second run: %+v", p)
	}
	b := f.anon(t)
	f.answer(b, f.qs[0], map[string]any{"selected": []string{"o2"}}, 200)
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/status", map[string]string{"status": "closed"}, 200, nil)
	f.teacher.Call("GET", "/api/teacher/polls/"+f.poll.ID+"/runs", nil, 200, &runs)
	if len(runs.Runs) != 2 || runs.Runs[0].N != 2 || runs.Runs[1].ID != first.ID {
		t.Fatalf("runs = %+v", runs.Runs)
	}
	f.teacher.Call("GET", "/api/teacher/poll-runs/"+first.ID, nil, 200, &rep)
	if len(rep.People) != 1 {
		t.Fatalf("first run lost its people: %+v", rep)
	}
}
