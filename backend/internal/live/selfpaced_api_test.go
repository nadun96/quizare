package live_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/live"
)

// selfPaced makes a self-paced session of the fixture's quiz (D-205).
func (f *fixture) selfPaced(t *testing.T, body map[string]any) live.Session {
	t.Helper()
	var sess live.Session
	f.teacher.Call("POST", "/api/teacher/quizzes/"+f.quiz.ID+"/sessions", body, 201, &sess)
	return sess
}

// D-205: a questionnaire open between two dates. Students start at once,
// with no teacher; proctoring only records by default.
func TestSelfPacedSession(t *testing.T) {
	f := setup(t, nil, nil, nil)
	now := f.clk.now()
	closes, opens := now.Add(time.Hour), now.Add(30*time.Minute)
	sess := f.selfPaced(t, map[string]any{"title": "Homework", "opens_at": opens, "closes_at": closes})
	if sess.ClosesAt == nil || !sess.ClosesAt.Equal(closes) || sess.OpensAt == nil || !sess.OpensAt.Equal(opens) {
		t.Fatalf("dates = %v %v", sess.OpensAt, sess.ClosesAt)
	}
	o := sess.Settings
	if o.AdmissionMode == nil || *o.AdmissionMode != "auto" || o.CountdownSeconds == nil || *o.CountdownSeconds != 0 ||
		o.StartMode == nil || *o.StartMode != "countdown" || o.ViolationPolicy == nil || *o.ViolationPolicy != "log_only" {
		t.Fatalf("settings = %s", o.JSON())
	}

	s := f.e.NewUser(auth.RoleStudent)
	code, body := s.Do("POST", "/api/join/sessions/"+sess.JoinCode, map[string]string{})
	if code != 409 || !strings.Contains(string(body), "not_open_yet") {
		t.Fatalf("before it opens: %d %s", code, body)
	}

	window := "/api/teacher/sessions/" + sess.ID + "/window"
	var moved live.Session
	f.teacher.Call("PUT", window, map[string]any{"opens_at": nil, "closes_at": closes}, 200, &moved)
	if moved.OpensAt != nil || moved.ClosesAt == nil {
		t.Fatalf("window = %v %v", moved.OpensAt, moved.ClosesAt)
	}
	var st live.StudentState
	s.Call("POST", "/api/join/sessions/"+sess.JoinCode, map[string]string{}, 200, &st)
	if st.State != live.StateInProgress || st.Question == nil {
		t.Fatalf("started at once? %+v", st)
	}

	f.teacher.Call("PUT", window, map[string]any{"closes_at": now.Add(-time.Minute)}, 400, nil)
	f.teacher.Call("PUT", window, map[string]any{"opens_at": closes.Add(time.Hour), "closes_at": closes}, 400, nil)
	f.teacher.Call("POST", "/api/teacher/quizzes/"+f.quiz.ID+"/sessions", map[string]any{"closes_at": now.Add(-time.Minute)}, 400, nil)
	f.teacher.Call("POST", "/api/teacher/quizzes/"+f.quiz.ID+"/sessions", map[string]any{"opens_at": closes, "closes_at": opens}, 400, nil)
	// A live session has no window to change.
	f.teacher.Call("PUT", "/api/teacher/sessions/"+f.sess.ID+"/window", map[string]any{"closes_at": closes}, 409, nil)

	strict := f.selfPaced(t, map[string]any{"closes_at": closes, "settings": map[string]any{"violation_policy": "invalidate"}})
	if p := strict.Settings.ViolationPolicy; p == nil || *p != "invalidate" {
		t.Fatalf("the teacher's policy should win: %v", p)
	}
}
