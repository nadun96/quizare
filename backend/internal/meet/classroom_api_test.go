package meet_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/grading"
	"github.com/nadun96/quizplatform/internal/meet"
)

// D-168: a classroom's Meetings tab lists every meeting made for it, current
// or archived, with how many came; its other teachers see them and their
// attendance; meetings count in the attendance report under their topic.
func TestClassroomMeetings(t *testing.T) {
	e := apptest.New(t)
	ctx := context.Background()
	owner := e.NewUser(auth.RoleTeacher)
	co := e.NewUser(auth.RoleTeacher)
	stranger := e.NewUser(auth.RoleTeacher)
	var c content.Classroom
	owner.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "Science"}, 201, &c)
	var md content.Module
	owner.Call("POST", "/api/teacher/classrooms/"+c.ID+"/modules", map[string]any{"name": "Term 1"}, 201, &md)
	var tp content.Topic
	owner.Call("POST", "/api/teacher/modules/"+md.ID+"/topics", map[string]any{"name": "Cells"}, 201, &tp)
	if _, err := e.Pool.Exec(ctx, `INSERT INTO content.classroom_teachers (classroom_id, user_id, status) VALUES ($1, $2, 'active')`, c.ID, co.User.ID); err != nil {
		t.Fatal(err)
	}
	student := e.NewUser(auth.RoleStudent)
	student.Call("POST", "/api/enrolments", map[string]string{"join_code": c.JoinCode}, 200, nil)
	if _, err := e.Pool.Exec(ctx, `UPDATE content.enrolments SET status = 'active' WHERE classroom_id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}

	a := create(t, owner, map[string]any{"title": "Lab talk", "topic_id": tp.ID})
	b := create(t, co, map[string]any{"title": "Revision", "classroom_id": c.ID})
	create(t, owner, map[string]any{"title": "Elsewhere"})
	if _, err := e.Pool.Exec(ctx, `INSERT INTO meet.attendance (meeting_id, user_id) VALUES ($1, $2), ($1, $3)`, a.ID, student.User.ID, owner.User.ID); err != nil {
		t.Fatal(err)
	}

	url := "/api/teacher/classrooms/" + c.ID + "/meetings"
	list := func(cl *apptest.Client, query string) []meet.ClassMeeting {
		t.Helper()
		var out struct{ Meetings []meet.ClassMeeting }
		cl.Call("GET", url+query, nil, 200, &out)
		return out.Meetings
	}
	got := list(owner, "")
	if len(got) != 2 {
		t.Fatalf("listed %d", len(got))
	}
	for _, m := range got {
		switch m.ID {
		case a.ID:
			if m.Topic != "Cells" || m.Attended != 1 || !m.Mine || m.Status != "open" {
				t.Fatalf("Lab talk = %+v", m)
			}
		case b.ID:
			if m.Mine || m.HostName != co.User.Name {
				t.Fatalf("Revision = %+v", m)
			}
		default:
			t.Fatalf("not the classroom's: %+v", m)
		}
	}
	if got := list(co, "?q=lab"); len(got) != 1 || got[0].ID != a.ID || got[0].Mine {
		t.Fatalf("co-teacher's search = %+v", got)
	}
	stranger.Call("GET", url, nil, 404, nil)
	owner.Call("GET", url+"?status=gone", nil, 422, nil)

	// Its classroom's teachers see who came; others don't.
	var att struct{ Attendance []meet.AttendanceRow }
	co.Call("GET", "/api/teacher/meetings/"+a.ID+"/attendance", nil, 200, &att)
	if len(att.Attendance) != 2 {
		t.Fatalf("attendance = %+v", att.Attendance)
	}
	stranger.Call("GET", "/api/teacher/meetings/"+a.ID+"/attendance", nil, 404, nil)

	// Ended, then archived: out of the current list, into the archive.
	owner.Call("POST", "/api/teacher/meetings/"+a.ID+"/end", nil, 204, nil)
	if got := list(owner, "?status=ended"); len(got) != 1 || got[0].ID != a.ID {
		t.Fatalf("ended = %+v", got)
	}
	co.Call("POST", "/api/teacher/archive/meeting/"+a.ID, nil, 404, nil) // the host's to archive
	owner.Call("POST", "/api/teacher/archive/meeting/"+a.ID, nil, 204, nil)
	if got := list(owner, ""); len(got) != 1 || got[0].ID != b.ID {
		t.Fatalf("current = %+v", got)
	}
	if got := list(owner, "?view=archived"); len(got) != 1 || got[0].ID != a.ID || got[0].ArchivedAt == nil {
		t.Fatalf("archived = %+v", got)
	}

	// In the attendance report under its topic, archived or not.
	var rep grading.Attendance
	from, to := time.Now().AddDate(0, 0, -1).Format("2006-01-02"), time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	owner.Call("GET", "/api/teacher/classrooms/"+c.ID+"/attendance?from="+from+"&to="+to, nil, 200, &rep)
	found := false
	for _, ev := range rep.Events {
		if ev.ID == a.ID {
			found = ev.Kind == "meeting" && ev.Topic == "Cells" && ev.Module == "Term 1"
		}
	}
	if !found {
		t.Fatalf("events = %+v", rep.Events)
	}
	for _, s := range rep.Students {
		if s.UserID == student.User.ID && !strings.Contains(strings.Join(s.Attended, ","), a.ID) {
			t.Fatalf("student's attendance = %+v", s)
		}
	}
}
