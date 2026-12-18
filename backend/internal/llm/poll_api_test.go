package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/llm"
	"github.com/nadun96/quizplatform/internal/poll"
)

type pollFx struct {
	e       *apptest.Env
	teacher *apptest.Client
	poll    poll.Poll
	qs      []poll.Question
	p       *fake
}

func pollSetup(t *testing.T, key bool, settings map[string]any, questions ...map[string]any) *pollFx {
	t.Helper()
	p := &fake{result: llm.GradeResult{Feedback: "Say which light.", Confidence: 0.9}}
	f := &pollFx{e: apptest.New(t, apptest.WithProviders(map[string]llm.Provider{"openai": p})), p: p}
	f.teacher = f.e.NewUser(auth.RoleTeacher)
	if key {
		f.teacher.Call("POST", "/api/teacher/llm-keys", map[string]any{"provider": "openai", "model": "gpt-test", "api_key": "sk-openai-1234"}, 201, nil)
	}
	st := map[string]any{"identity": "anonymous", "audience": "anyone", "pacing": "self", "show_results": "never", "allow_edit": true}
	for k, v := range settings {
		st[k] = v
	}
	f.teacher.Call("POST", "/api/teacher/polls", map[string]any{"title": "P", "settings": st}, 201, &f.poll)
	for _, in := range questions {
		var q poll.Question
		f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/questions", in, 201, &q)
		f.qs = append(f.qs, q)
	}
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/status", map[string]any{"status": "open"}, 200, nil)
	return f
}

func (f *pollFx) join(t *testing.T) *apptest.Client {
	t.Helper()
	c := f.e.Client()
	var j poll.JoinResult
	c.Call("POST", "/api/polls/"+f.poll.JoinCode+"/join", map[string]any{}, 200, &j)
	c.Headers = map[string]string{poll.TokenHeader: j.Token}
	return c
}

func (f *pollFx) answer(c *apptest.Client, q int, v map[string]any) (res poll.AnswerResult) {
	c.Call("PUT", "/api/polls/"+f.poll.JoinCode+"/answers/"+f.qs[q].ID, map[string]any{"value": v}, 200, &res)
	return res
}

func (f *pollFx) mine(c *apptest.Client, q int) poll.Feedback {
	var out struct{ Feedback map[string]poll.Feedback }
	c.Call("GET", "/api/polls/"+f.poll.JoinCode+"/feedback", nil, 200, &out)
	return out.Feedback[f.qs[q].ID]
}

// run drains the poll feedback jobs and returns how many requests reached the AI.
func (f *pollFx) run(t *testing.T) int {
	t.Helper()
	before := len(f.p.reqs)
	// They wait a few seconds for the answer to settle.
	if _, err := f.e.Pool.Exec(context.Background(), `UPDATE river_job SET state='available' WHERE kind='llm_poll_feedback' AND state='scheduled'`); err != nil {
		t.Fatal(err)
	}
	for _, raw := range f.e.TakeJobs("llm_poll_feedback") {
		var a llm.PollArgs
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatal(err)
		}
		if err := f.e.App.LLM.ProcessPoll(context.Background(), a.Job); err != nil {
			var perm *llm.PermanentError
			if !errors.As(err, &perm) {
				t.Fatal(err)
			}
			f.e.App.Poll.FeedbackFailed(context.Background(), a.Job, perm.Reason)
		}
	}
	return len(f.p.reqs) - before
}

func (f *pollFx) state() (st poll.FeedbackState) {
	f.teacher.Call("GET", "/api/teacher/polls/"+f.poll.ID+"/feedback", nil, 200, &st)
	return st
}

var essayAI = map[string]any{"type": "ESSAY", "text": "How do plants eat?", "ai": map[string]any{"guidance": "Answer in Sinhala", "rubric": "SECRET RUBRIC"}}

// D-182: each participant gets feedback on their own answer, in turn.
func TestPollFeedback(t *testing.T) {
	f := pollSetup(t, true, nil, essayAI, map[string]any{"type": "SHORT_TEXT", "text": "Name?"})
	a, b := f.join(t), f.join(t)

	// What the teacher tells the AI stays with the teacher.
	_, raw := a.Do("GET", "/api/polls/"+f.poll.JoinCode, nil)
	if s := string(raw); strings.Contains(s, "SECRET") || strings.Contains(s, "Sinhala") || !strings.Contains(s, `"ai_feedback":true`) {
		t.Fatalf("participant sees: %s", s)
	}
	if r := f.answer(a, 0, map[string]any{"text": "with light, mail me at kid@example.com"}); r.Feedback == nil || r.Feedback.Status != "pending" || r.Feedback.Ahead != 0 {
		t.Fatalf("queued: %+v", r.Feedback)
	}
	if r := f.answer(b, 0, map[string]any{"text": "sun"}); r.Feedback == nil || r.Feedback.Ahead != 1 {
		t.Fatalf("second in the queue: %+v", r.Feedback)
	}
	if r := f.answer(a, 1, map[string]any{"text": "Ann"}); r.Feedback != nil {
		t.Fatalf("a question that doesn't ask: %+v", r.Feedback)
	}
	if st := f.state(); !st.HasKey || st.Questions[f.qs[0].ID].Waiting != 2 || len(st.Questions) != 1 {
		t.Fatalf("teacher: %+v", st)
	}
	// Changed while waiting: judged once, as it ended up; the same again costs nothing.
	f.answer(b, 0, map[string]any{"text": "sunlight and water"})
	f.answer(b, 0, map[string]any{"text": "sunlight and water"})
	if n := f.run(t); n != 2 {
		t.Fatalf("AI calls = %d", n)
	}
	r := f.p.reqs[0]
	if !r.NoMark || r.Guidance != "Answer in Sinhala" || r.Rubric != "SECRET RUBRIC" || strings.Contains(r.Answer, "kid@") || !strings.HasPrefix(r.Pseudonym, "student-") {
		t.Fatalf("request: %+v", r)
	}
	if got := f.mine(b, 0); got.Status != "done" || got.Text != "Say which light." {
		t.Fatalf("%+v", got)
	}
	var rows struct{ Answers []poll.AnswerRow }
	f.teacher.Call("GET", "/api/teacher/polls/"+f.poll.ID+"/questions/"+f.qs[0].ID+"/answers", nil, 200, &rows)
	if len(rows.Answers) != 2 || rows.Answers[0].Feedback == "" || rows.Answers[0].FeedbackStatus != "done" {
		t.Fatalf("teacher's answers: %+v", rows)
	}
	// Clearing the answer takes its feedback with it.
	f.answer(b, 0, map[string]any{})
	if got := f.mine(b, 0); got.Status != "" {
		t.Fatalf("after clearing: %+v", got)
	}
	// A stranger sees nothing.
	if got := f.mine(f.e.Client(), 0); got.Status != "" {
		t.Fatalf("stranger: %+v", got)
	}

	// The paper to print has the answers with their feedback (D-183).
	var paper poll.Paper
	f.teacher.Call("GET", "/api/teacher/polls/"+f.poll.ID+"/paper", nil, 200, &paper)
	if len(paper.Questions) != 2 || len(paper.People) != 2 || paper.People[0].Feedback[f.qs[0].ID] != "Say which light." || len(paper.People[0].Answers) != 2 || len(paper.People[1].Answers) != 0 {
		t.Fatalf("paper: %+v", paper)
	}
	f.e.NewUser(auth.RoleTeacher).Call("GET", "/api/teacher/polls/"+f.poll.ID+"/paper", nil, 404, nil)

	// Run again: the feedback stays with the run that ended.
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/status", map[string]any{"status": "closed"}, 200, nil)
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/runs", nil, 200, nil)
	var runs struct{ Runs []poll.Run }
	f.teacher.Call("GET", "/api/teacher/polls/"+f.poll.ID+"/runs", nil, 200, &runs)
	var rep poll.RunReport
	f.teacher.Call("GET", "/api/teacher/poll-runs/"+runs.Runs[1].ID, nil, 200, &rep)
	if len(rep.People) != 2 || rep.People[0].Feedback[f.qs[0].ID] != "Say which light." || len(rep.People[1].Feedback) != 0 {
		t.Fatalf("kept: %+v", rep.People)
	}
}

// Feedback would give the right answer away, so it waits until that's shown.
func TestPollFeedbackHeld(t *testing.T) {
	f := pollSetup(t, true, map[string]any{"scoring": true, "show_answers": "after_close"},
		map[string]any{"type": "SINGLE", "text": "Pick", "body": map[string]any{"options": []map[string]string{{"text": "Red"}, {"text": "Blue"}}}, "key": map[string]any{"correct": []string{"o2"}}, "ai": map[string]any{}})
	a := f.join(t)
	f.answer(a, 0, map[string]any{"selected": []string{"o1"}})
	f.run(t)
	if r := f.p.reqs[0]; r.Answer != "Red" || r.ModelAnswer != "Blue" {
		t.Fatalf("%+v", r)
	}
	if got := f.mine(a, 0); got.Status != "held" || got.Text != "" {
		t.Fatalf("before: %+v", got)
	}
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/status", map[string]any{"status": "closed"}, 200, nil)
	if got := f.mine(a, 0); got.Status != "done" || got.Text == "" {
		t.Fatalf("after: %+v", got)
	}
	// Runs keep right answers and scores for a printed paper (D-183).
	var runs struct{ Runs []poll.Run }
	f.teacher.Call("GET", "/api/teacher/polls/"+f.poll.ID+"/runs", nil, 200, &runs)
	var rep poll.RunReport
	f.teacher.Call("GET", "/api/teacher/poll-runs/"+runs.Runs[0].ID, nil, 200, &rep)
	if !rep.Scoring || rep.Questions[0].Key == nil || rep.Questions[0].Key.Correct[0] != "o2" {
		t.Fatalf("run: %+v", rep)
	}
	if got, ok := rep.People[0].Scores[f.qs[0].ID]; !ok || got != 0 {
		t.Fatalf("scores: %+v", rep.People[0])
	}
}

// Without a key nothing waits; once there is one the teacher can ask for the
// answers so far, again after changing the guidance, and after failures.
func TestPollFeedbackLater(t *testing.T) {
	f := pollSetup(t, false, nil, essayAI)
	ask := "/api/teacher/polls/" + f.poll.ID + "/feedback"
	a := f.join(t)
	if r := f.answer(a, 0, map[string]any{"text": "light"}); r.Feedback != nil {
		t.Fatalf("%+v", r.Feedback)
	}
	body := map[string]any{"question_id": f.qs[0].ID}
	f.teacher.Call("POST", ask, body, 409, nil)
	if st := f.state(); st.HasKey || st.Questions[f.qs[0].ID].None != 1 {
		t.Fatalf("%+v", st)
	}
	f.teacher.Call("POST", "/api/teacher/llm-keys", map[string]any{"provider": "openai", "model": "gpt-test", "api_key": "sk-openai-1234"}, 201, nil)
	var out map[string]int
	f.teacher.Call("POST", ask, body, 200, &out)
	if out["queued"] != 1 {
		t.Fatalf("%+v", out)
	}
	f.p.err = &llm.PermanentError{Reason: "bad key"}
	f.run(t)
	if st := f.state(); st.Questions[f.qs[0].ID].Failed != 1 || st.Questions[f.qs[0].ID].Error != "bad key" {
		t.Fatalf("%+v", st)
	}
	if got := f.mine(a, 0); got.Status != "failed" || got.Text != "" {
		t.Fatalf("the participant isn't told why: %+v", got)
	}
	f.p.err = nil
	f.teacher.Call("POST", ask, body, 200, &out)
	f.run(t)
	f.teacher.Call("POST", ask, body, 200, &out)
	if out["queued"] != 0 || f.mine(a, 0).Status != "done" {
		t.Fatalf("done already: %+v", out)
	}
	body["again"] = true
	f.teacher.Call("POST", ask, body, 200, &out)
	if out["queued"] != 1 || f.run(t) != 1 {
		t.Fatalf("again: %+v", out)
	}
	f.e.NewUser(auth.RoleTeacher).Call("POST", ask, body, 404, nil)

	// One participant can't spend the key without end.
	f.p.reqs = nil
	for i := range 30 {
		f.answer(a, 0, map[string]any{"text": strings.Repeat("x", i+1)})
		f.run(t)
	}
	if n := len(f.p.reqs); n == 0 || n > 10 {
		t.Fatalf("calls for one participant = %d", n)
	}
	if got := f.mine(a, 0); got.Status != "" {
		t.Fatalf("feedback about an older answer: %+v", got)
	}

	// The AI can't read recordings; guidance has a limit.
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/questions", map[string]any{"type": "AUDIO", "text": "Sing", "ai": map[string]any{}}, 422, nil)
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/questions", map[string]any{"type": "ESSAY", "text": "E", "ai": map[string]any{"guidance": strings.Repeat("ක", 2001)}}, 422, nil)
}
