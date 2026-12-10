package poll_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/poll"
	"github.com/nadun96/quizplatform/internal/presentation"
)

// D-176: a lecture presentation's polls: made from the presentation, in its
// topic; open ones shown to the course's students following it.
func TestLecturePolls(t *testing.T) {
	e := apptest.New(t)
	teacher := e.NewUser(auth.RoleTeacher)
	var c content.Classroom
	teacher.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "Biology"}, 201, &c)
	var m content.Module
	teacher.Call("POST", "/api/teacher/classrooms/"+c.ID+"/modules", map[string]any{"name": "M"}, 201, &m)
	var tp content.Topic
	teacher.Call("POST", "/api/teacher/modules/"+m.ID+"/topics", map[string]any{"name": "Cells"}, 201, &tp)
	var pr presentation.Presentation
	teacher.Call("POST", "/api/teacher/topics/"+tp.ID+"/presentations", map[string]any{"title": "Cell lecture"}, 201, &pr)
	student, outsider := e.NewUser(auth.RoleStudent), e.NewUser(auth.RoleStudent)
	student.Call("POST", "/api/enrolments", map[string]string{"join_code": c.JoinCode}, 200, nil)
	if _, err := e.Pool.Exec(t.Context(), `UPDATE content.enrolments SET status = 'active' WHERE classroom_id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}

	e.NewUser(auth.RoleTeacher).Call("POST", "/api/teacher/polls", map[string]any{"title": "X", "presentation_id": pr.ID}, 422, nil)
	var p poll.Poll
	teacher.Call("POST", "/api/teacher/polls", map[string]any{"title": "Which organelle?", "presentation_id": pr.ID,
		"settings": map[string]any{"identity": "identified", "audience": "classroom", "pacing": "presenter", "show_results": "live", "groups": "categories"}}, 201, &p)
	if p.PresentationID == nil || *p.PresentationID != pr.ID || p.TopicID == nil || *p.TopicID != tp.ID || p.ClassroomID == nil || *p.ClassroomID != c.ID {
		t.Fatalf("poll = %+v", p)
	}
	var list struct{ Polls []poll.Poll }
	teacher.Call("GET", "/api/teacher/polls?presentation_id="+pr.ID, nil, 200, &list)
	if len(list.Polls) != 1 {
		t.Fatalf("listed %d", len(list.Polls))
	}

	var open struct{ Polls []poll.LecturePoll }
	student.Call("GET", "/api/lecture-polls/"+pr.ID, nil, 200, &open)
	if len(open.Polls) != 0 {
		t.Fatalf("draft shown: %+v", open.Polls)
	}
	teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/questions", singleQ, 201, nil)
	teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/status", map[string]string{"status": "open"}, 200, nil)
	student.Call("GET", "/api/lecture-polls/"+pr.ID, nil, 200, &open)
	if len(open.Polls) != 1 || open.Polls[0].JoinCode != p.JoinCode || open.Polls[0].Groups != "categories" {
		t.Fatalf("open = %+v", open.Polls)
	}
	outsider.Call("GET", "/api/lecture-polls/"+pr.ID, nil, 200, &open)
	if len(open.Polls) != 0 {
		t.Fatalf("outsider sees %+v", open.Polls)
	}
}
