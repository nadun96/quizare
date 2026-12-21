package tutor_test

import (
	"testing"

	"github.com/nadun96/quizplatform/tutoring/internal/tutor"
)

// What a finished session leaves its teachers (D-199): who came, the chat and
// the recordings, also for a co-teacher who never went in.
func TestPastSessionDetails(t *testing.T) {
	f := setup(t, "auto")
	co := f.e.NewPerson("teacher", "Mr Silva")
	other := f.e.NewPerson("teacher", "Someone else")
	f.teacher.Call("POST", f.path("/coteachers"), map[string]string{"email": co.Email}, 201, nil)
	ann := f.student("Ann")
	f.join(ann, 200)
	q := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.e.Pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	q(`INSERT INTO tutoring.visits (session_id, user_id, joined_at, left_at) VALUES ($1, $2, now() - interval '20 min', now() - interval '10 min'), ($1, $2, now() - interval '5 min', now())`, f.sess.ID, ann.ID)
	q(`INSERT INTO tutoring.messages (session_id, user_id, name, from_teacher, audience, text) VALUES ($1, $2, 'Ann', false, 'teachers', 'Is it 42?')`, f.sess.ID, ann.ID)
	q(`INSERT INTO tutoring.recordings (session_id, started_by, started_by_name, status, mime, ended_at, expires_at) VALUES ($1, $2, 'Ms Perera', 'stopped', 'video/webm', now(), now() + interval '2 days')`, f.sess.ID, f.teacher.ID)
	q(`UPDATE tutoring.sessions SET status = 'ended', started_at = now() - interval '20 min', ended_at = now() WHERE id = $1`, f.sess.ID)

	var list struct{ Sessions []tutor.Session }
	f.teacher.Call("GET", "/api/sessions?view=past", nil, 200, &list)
	if len(list.Sessions) != 1 || *list.Sessions[0].People != 1 || *list.Sessions[0].Recordings != 1 {
		t.Fatalf("list = %+v", list.Sessions)
	}
	for _, p := range []interface {
		Call(method, path string, body any, want int, into any)
	}{f.teacher, co} { // neither went in
		var s tutor.Session
		p.Call("GET", f.path("/summary"), nil, 200, &s)
		if s.Status != "ended" || *s.People != 1 || *s.Recordings != 1 {
			t.Fatalf("summary = %+v", s)
		}
		var att struct{ Attendance []tutor.Attendee }
		p.Call("GET", f.path("/attendance"), nil, 200, &att)
		if len(att.Attendance) != 1 || att.Attendance[0].Visits != 2 || att.Attendance[0].Seconds < 890 {
			t.Fatalf("attendance = %+v", att.Attendance)
		}
		var chat struct{ Messages []tutor.Message }
		p.Call("GET", f.path("/chat"), nil, 200, &chat)
		if len(chat.Messages) != 1 {
			t.Fatalf("chat = %+v", chat.Messages)
		}
		var rec struct{ Recordings []tutor.Recording }
		p.Call("GET", f.path("/recordings"), nil, 200, &rec)
		if len(rec.Recordings) != 1 || rec.Recordings[0].Lead != (p == f.teacher) {
			t.Fatalf("recordings = %+v", rec.Recordings)
		}
	}
	for _, rest := range []string{"/summary", "/attendance", "/chat"} {
		other.Call("GET", f.path(rest), nil, 404, nil)
	}
	ann.Call("GET", f.path("/summary"), nil, 404, nil)
	ann.Call("GET", f.path("/attendance"), nil, 404, nil)
	var none struct{ Recordings []tutor.Recording }
	other.Call("GET", f.path("/recordings"), nil, 200, &none)
	if len(none.Recordings) != 0 {
		t.Fatal("another teacher sees the recordings")
	}
}
