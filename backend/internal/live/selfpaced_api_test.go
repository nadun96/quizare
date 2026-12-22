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

// D-205: a questionnaire doesn't end when it goes quiet; it ends at its
// closing time, handing in attempts still open so they are marked.
func TestSelfPacedEndsAtClose(t *testing.T) {
	f := setup(t, nil, nil, nil)
	closes := f.clk.now().Add(time.Hour)
	f.sess = f.selfPaced(t, map[string]any{"closes_at": closes})
	done, st := f.join(t)
	done.Call("POST", "/api/attempts/"+st.AttemptID+"/submit", nil, 200, nil)
	f.e.TakeJobs("evaluate_attempt")
	status := func() string {
		var d live.Dashboard
		f.teacher.Call("GET", "/api/teacher/sessions/"+f.sess.ID, nil, 200, &d)
		return d.Session.Status
	}
	f.clk.add(live.AutoEndQuiet + time.Minute) // everyone finished and quiet
	f.tick(t)
	if s := status(); s != "live" {
		t.Fatalf("ended before closing: %s", s)
	}
	_, open := f.join(t)
	f.clk.add(time.Hour)
	f.tick(t)
	if s := status(); s != "ended" {
		t.Fatalf("still %s after closing", s)
	}
	found := false
	for _, r := range sessionResults(t, f) {
		if r.AttemptID == open.AttemptID {
			found = r.State == live.StateSubmitted
		}
	}
	if !found || len(f.e.TakeJobs("evaluate_attempt")) == 0 {
		t.Fatal("the open attempt wasn't handed in and marked")
	}
}
