package analytics_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nadun96/quizplatform/internal/analytics"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/live"
	"github.com/nadun96/quizplatform/internal/quiz"
)

// D-198: while the quiz runs, its teacher sees how far everyone is and how
// the answers split, before anyone hands in.
func TestSessionProgress(t *testing.T) {
	f := setup(t)
	sess := f.session(t)
	now := time.Now()
	f.e.App.Analytics.SetClock(func() time.Time { return now })
	url := "/api/teacher/sessions/" + sess.ID + "/progress"
	view := func() analytics.ProgressView {
		t.Helper()
		now = now.Add(time.Minute) // past the short cache
		var v analytics.ProgressView
		f.teacher.Call("GET", url, nil, 200, &v)
		return v
	}
	if v := view(); len(v.Questions) != 2 || v.Questions[0].Answered != 0 || v.Questions[0].RightPct != nil {
		t.Fatalf("nobody yet: %+v", v)
	}
	f.take(t, sess, "S1", "Ann", "o1", "100")
	f.take(t, sess, "S2", "Ben", "o2", "")

	// Cat has answered the first question and is still on it.
	c := f.e.Client()
	c.Call("POST", "/api/auth/register", map[string]string{"email": "s3@example.com", "name": "Cat Perera", "password": "password123", "role": "student"}, 201, nil)
	var st live.StudentState
	c.Call("POST", "/api/join/sessions/"+sess.JoinCode, map[string]string{"student_number": "S3"}, 200, &st)
	f.teacher.Call("POST", "/api/teacher/sessions/"+sess.ID+"/admit", map[string]any{"attempt_ids": []string{st.AttemptID}}, 200, nil)
	c.Call("POST", "/api/attempts/"+st.AttemptID+"/start", nil, 200, &st)
	save := func(id string) {
		t.Helper()
		c.Call("PUT", "/api/attempts/"+st.AttemptID+"/answers/"+st.Question.ID, map[string]any{"response": quiz.Response{Selected: []string{id}}, "seq": 1}, 200, nil)
	}
	save("o2")

	v := view()
	q := v.Questions[0]
	if v.States["submitted"] != 2 || v.States["in_progress"] != 1 || q.Given != 3 || q.Here != 1 || q.Answered != 3 {
		t.Fatalf("progress: %+v %+v", v.States, q)
	}
	if q.Result.Counts["o1"] != 1 || q.Result.Counts["o2"] != 2 || q.RightPct == nil || *q.RightPct != 33 || q.Key == nil || q.Key.Correct[0] != "o1" {
		t.Fatalf("results: %+v", q)
	}
	if b := v.Questions[1]; b.Answered != 1 || b.RightPct == nil || *b.RightPct != 100 || b.Result.BlankWords["1"][0].Word != "100" {
		t.Fatalf("blank: %+v", b)
	}
	// A changed answer moves the bars.
	save("o1")
	if q := view().Questions[0]; q.Result.Counts["o1"] != 2 || q.Result.Counts["o2"] != 1 || *q.RightPct != 67 {
		t.Fatalf("after changing: %+v", q)
	}
	// Nobody is named, and only the course's teachers may look.
	if _, body := f.teacher.Do("GET", url, nil); strings.Contains(string(body), "Perera") || strings.Contains(string(body), st.AttemptID) {
		t.Fatalf("names someone: %s", body)
	}
	c.Call("GET", url, nil, 403, nil)
	f.e.NewUser(auth.RoleTeacher).Call("GET", url, nil, 404, nil)
}
