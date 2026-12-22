package dashboard_test

import (
	"testing"
	"time"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/dashboard"
	"github.com/nadun96/quizplatform/internal/live"
)

// D-205: a questionnaire is homework with a closing date, not a live quiz:
// it waits in Upcoming until it opens and is Due until it closes.
func TestSelfPacedOnCoursePage(t *testing.T) {
	e := apptest.New(t)
	teacher, student := e.NewUser(auth.RoleTeacher), e.NewUser(auth.RoleStudent)
	var c content.Classroom
	teacher.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "Science"}, 201, &c)
	var m content.Module
	teacher.Call("POST", "/api/teacher/classrooms/"+c.ID+"/modules", map[string]any{"name": "M"}, 201, &m)
	var tp content.Topic
	teacher.Call("POST", "/api/teacher/modules/"+m.ID+"/topics", map[string]any{"name": "T"}, 201, &tp)
	student.Call("POST", "/api/enrolments", map[string]string{"join_code": c.JoinCode}, 200, nil)
	var q struct{ ID string }
	teacher.Call("POST", "/api/teacher/topics/"+tp.ID+"/quizzes", map[string]any{"title": "Cells"}, 201, &q)
	teacher.Raw("POST", "/api/teacher/quizzes/"+q.ID+"/questions/import", "text/csv", []byte("question_code,type,question_text,options,correct_answer,marks\nQ1,SINGLE,A?,A|B,A,4\n"))
	teacher.Call("POST", "/api/teacher/quizzes/"+q.ID+"/status", map[string]any{"status": "ready"}, 200, nil)
	now := time.Now()
	make := func(title string, opens *time.Time, closes time.Time) live.Session {
		var s live.Session
		teacher.Call("POST", "/api/teacher/quizzes/"+q.ID+"/sessions", map[string]any{"title": title, "opens_at": opens, "closes_at": closes}, 201, &s)
		return s
	}
	tomorrow := now.Add(24 * time.Hour)
	make("Later", &tomorrow, now.Add(72*time.Hour))
	week := make("This week", nil, now.Add(5*24*time.Hour))
	make("Tonight", nil, now.Add(12*time.Hour))

	view := func() dashboard.ClassroomWork {
		var w dashboard.ClassroomWork
		student.Call("GET", "/api/my/classrooms/"+c.ID+"/work", nil, 200, &w)
		return w
	}
	find := func(list []dashboard.Item, title string) *dashboard.Item {
		for i := range list {
			if list[i].Title == title {
				return &list[i]
			}
		}
		return nil
	}
	w := view()
	if len(w.Live) != 0 {
		t.Fatalf("questionnaires aren't live quizzes: %+v", w.Live)
	}
	if it := find(w.Upcoming, "Later"); it == nil || it.Status != "opens" || !it.SelfPaced || it.At == nil || it.At.Sub(tomorrow).Abs() > time.Second {
		t.Fatalf("later = %+v", it)
	}
	it := find(w.Due, "This week")
	if it == nil || it.Status != "due" || !it.SelfPaced || it.Href != "/j/"+week.JoinCode {
		t.Fatalf("this week = %+v", it)
	}
	if it := find(w.Due, "Tonight"); it == nil || it.Status != "due_soon" {
		t.Fatalf("tonight = %+v", it)
	}

	// Started: it goes on to the attempt. Handed in: no longer due.
	var st live.StudentState
	student.Call("POST", "/api/join/sessions/"+week.JoinCode, map[string]string{}, 200, &st)
	if it := find(view().Due, "This week"); it == nil || it.Href != "/attempt/"+st.AttemptID {
		t.Fatalf("started = %+v", it)
	}
	student.Call("POST", "/api/attempts/"+st.AttemptID+"/submit", nil, 200, nil)
	if it := find(view().Due, "This week"); it != nil {
		t.Fatalf("handed in but still due: %+v", it)
	}
}
