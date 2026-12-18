package llm_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nadun96/quizplatform/internal/eval"
	"github.com/nadun96/quizplatform/internal/llm"
)

func (f *fx) key(t *testing.T) {
	t.Helper()
	f.teacher.Call("POST", "/api/teacher/llm-keys", map[string]any{"provider": "openai", "model": "gpt-test", "api_key": "sk-openai-1234"}, 201, nil)
}

func (f *fx) batch(t *testing.T, method string, body any, status int) eval.BatchState {
	t.Helper()
	var st eval.BatchState
	f.teacher.Call(method, "/api/teacher/sessions/"+f.sess.ID+"/ai-batch", body, status, &st)
	return st
}

// D-179: answers wait until the teacher starts the batch, now or at a time.
func TestBatchWaitsForTheTeacher(t *testing.T) {
	f := setup(t, map[string]any{"ai_marking": "manual"})
	f.key(t)
	a, b := f.take(t, "Plants use light energy to make glucose"), f.take(t, "Plants eat sunlight for breakfast every day")
	if n := f.runLLM(t); n != 0 {
		t.Fatalf("%d answers went to the AI before the batch", n)
	}
	r := result(t, f, a)
	if r.Complete || r.Marks[1].Status != "pending" || !r.Marks[1].AIWaiting {
		t.Fatalf("waiting mark: %+v", r.Marks[1])
	}
	st := f.batch(t, "GET", nil, 200)
	if st.Mode != "manual" || st.Waiting != 2 || st.InQueue != 0 || st.RunAt != nil {
		t.Fatalf("state: %+v", st)
	}
	// Marked by the teacher meanwhile: nothing left to ask the AI.
	f.teacher.Call("PUT", "/api/teacher/marks/"+b+"/"+r.Marks[1].QuestionID, map[string]any{"score": 2}, 200, nil)

	// At a time: the job does the work then, unless moved or cancelled.
	at := time.Now().Add(2 * time.Hour)
	if st = f.batch(t, "POST", map[string]any{"at": at}, 200); st.RunAt == nil || st.Waiting != 1 {
		t.Fatalf("scheduled: %+v", st)
	}
	first := eval.BatchArgs{SessionID: f.sess.ID, At: st.RunAt.Unix()}
	moved := f.batch(t, "POST", map[string]any{"at": at.Add(time.Hour)}, 200)
	if err := f.e.App.Eval.Batch(context.Background(), first); err != nil || len(f.e.TakeJobs("llm_mark")) != 0 {
		t.Fatalf("the old time still ran: %v", err)
	}
	if st = f.batch(t, "DELETE", nil, 200); st.RunAt != nil || st.Waiting != 1 {
		t.Fatalf("cancelled: %+v", st)
	}
	if err := f.e.App.Eval.Batch(context.Background(), eval.BatchArgs{SessionID: f.sess.ID, At: moved.RunAt.Unix()}); err != nil || len(f.e.TakeJobs("llm_mark")) != 0 {
		t.Fatalf("a cancelled batch ran: %v", err)
	}
	f.batch(t, "POST", map[string]any{"at": time.Now().Add(-time.Hour)}, 422)
	f.e.NewUser("teacher").Call("POST", "/api/teacher/sessions/"+f.sess.ID+"/ai-batch", map[string]any{}, 404, nil)

	if st = f.batch(t, "POST", map[string]any{}, 200); st.Waiting != 0 || st.InQueue != 1 || st.Queued != 1 || st.RanAt == nil {
		t.Fatalf("started: %+v", st)
	}
	if n := f.runLLM(t); n != 1 {
		t.Fatalf("llm jobs = %d", n)
	}
	if r = result(t, f, a); !r.Complete || *r.Marks[1].Score != 4 || r.Marks[1].AIWaiting {
		t.Fatalf("marked: %+v", r.Marks[1])
	}
	if r = result(t, f, b); *r.Marks[1].Score != 2 {
		t.Fatalf("the teacher's mark was replaced: %+v", r.Marks[1])
	}
}

// D-179: the whole class is marked when the session ends, and an attempt
// evaluated after that goes at once.
func TestBatchAtSessionEnd(t *testing.T) {
	f := setup(t, map[string]any{"ai_marking": "on_session_end"})
	f.key(t)
	f.take(t, "Plants use light energy to make glucose")
	if n := f.runLLM(t); n != 0 {
		t.Fatalf("%d answers went early", n)
	}
	f.teacher.Call("POST", "/api/teacher/sessions/"+f.sess.ID+"/end", nil, 204, nil)
	var n int
	if err := f.e.Pool.QueryRow(context.Background(), `SELECT count(*) FROM river_job WHERE kind='ai_batch' AND state='scheduled'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("batch jobs = %d %v", n, err)
	}
	if err := f.e.App.Eval.Batch(context.Background(), eval.BatchArgs{SessionID: f.sess.ID}); err != nil {
		t.Fatal(err)
	}
	if n := f.runLLM(t); n != 1 {
		t.Fatalf("llm jobs = %d", n)
	}
}

// Without an AI key the batch hands the answers to the teacher (BR-11).
func TestBatchWithoutKey(t *testing.T) {
	f := setup(t, map[string]any{"ai_marking": "manual"})
	id := f.take(t, "Plants use light energy to make glucose")
	if st := f.batch(t, "POST", map[string]any{}, 200); st.Waiting != 0 || st.InQueue != 0 {
		t.Fatalf("%+v", st)
	}
	if r := result(t, f, id); r.Marks[1].Status != "needs_manual" {
		t.Fatalf("%+v", r.Marks[1])
	}
}

// D-180: feedback for the questions the teacher picks, agreeing with the mark
// as it stands and following the teacher's guidance.
func TestFeedbackForChosenQuestions(t *testing.T) {
	f := setup(t, map[string]any{"ai_guidance": "Answer in Sinhala"})
	f.key(t)
	id := f.take(t, "Plants use light energy to make glucose")
	f.runLLM(t)
	q1 := result(t, f, id).Marks[0].QuestionID
	f.teacher.Call("PUT", "/api/teacher/marks/"+id+"/"+q1, map[string]any{"score": 0.5}, 200, nil)
	f.batch(t, "POST", map[string]any{"feedback_for": []string{q1}}, 200)
	if n := f.runLLM(t); n != 1 {
		t.Fatalf("llm jobs = %d", n)
	}
	last := f.p.reqs[len(f.p.reqs)-1]
	if !last.FeedbackOnly || last.KnownScore != 0.5 || last.Guidance != "Answer in Sinhala" {
		t.Fatalf("request: %+v", last)
	}
	if r := result(t, f, id); *r.Marks[0].Score != 0.5 || r.Marks[0].AIFeedback == "" {
		t.Fatalf("%+v", r.Marks[0])
	}
}

// D-180: a rubric of criteria is marked part by part; the teacher can change
// each part, and students see the parts with their feedback but never the guide.
func TestRubricCriteria(t *testing.T) {
	f := setup(t, nil)
	f.key(t)
	var qs struct{ Questions []map[string]any }
	f.teacher.Call("GET", "/api/teacher/quizzes/"+f.sess.QuizID+"/questions", nil, 200, &qs)
	q := qs.Questions[1]
	put := func(criteria []map[string]any, status int) {
		f.teacher.Call("PUT", "/api/teacher/questions/"+q["id"].(string), map[string]any{"code": q["code"], "type": q["type"], "text": q["text"], "body": q["body"],
			"marks": 5, "key": map[string]any{"model_answer": "x", "criteria": criteria}, "settings": map[string]any{"evaluation_method": "llm"}}, status, nil)
	}
	put([]map[string]any{{"name": "Light", "marks": 2}, {"name": "Glucose", "marks": 2}}, 422) // makes 4, not 5
	put([]map[string]any{{"name": "Light", "description": "SECRET GUIDE", "marks": 2}, {"name": "Glucose", "marks": 3}}, 200)
	f.teacher.Call("POST", "/api/teacher/quizzes/"+f.sess.QuizID+"/status", map[string]any{"status": "ready"}, 200, nil)
	f.teacher.Call("POST", "/api/teacher/quizzes/"+f.sess.QuizID+"/sessions", map[string]any{}, 201, &f.sess)

	if err := json.Unmarshal([]byte(`{"score":99,"rationale":"r","feedback":"f","confidence":0.9,"criteria":[{"id":"c1","score":1.5,"comment":"names light"},{"id":"c2","score":9,"comment":"yes"}]}`), &f.p.result); err != nil {
		t.Fatal(err)
	}
	id := f.take(t, "Plants use light energy to make glucose")
	f.runLLM(t)
	m := result(t, f, id).Marks[1]
	if *m.Score != 4.5 || len(m.Criteria) != 2 || m.Criteria[0].Score != 1.5 || m.Criteria[1].Score != 3 || !m.Flagged || !strings.Contains(m.FlagReason, "Glucose") {
		t.Fatalf("mark: %+v", m)
	}
	f.teacher.Call("PUT", "/api/teacher/marks/"+id+"/"+m.QuestionID, map[string]any{"criteria": map[string]float64{"c1": 3, "c2": 1}}, 422, nil)
	f.teacher.Call("PUT", "/api/teacher/marks/"+id+"/"+m.QuestionID, map[string]any{"criteria": map[string]float64{"c1": 2, "c2": 1}}, 200, &m)
	if *m.Score != 3 || m.Criteria[0].Score != 2 || m.Status != "overridden" {
		t.Fatalf("by criteria: %+v", m)
	}
	if got := (llm.GradeRequest{Criteria: f.p.reqs[len(f.p.reqs)-1].Criteria}).Criteria; len(got) != 2 {
		t.Fatalf("criteria not sent: %+v", got)
	}
}

// D-180: feedback settings for many questions at once keep their other settings.
func TestBulkFeedback(t *testing.T) {
	f := setup(t, nil)
	path := "/api/teacher/quizzes/" + f.sess.QuizID + "/questions"
	var qs struct {
		Questions []struct {
			ID       string
			Settings map[string]any
		}
	}
	f.teacher.Call("GET", path, nil, 200, &qs)
	ids := []string{qs.Questions[1].ID}
	f.teacher.Call("POST", path+"/bulk", map[string]any{"action": "feedback", "ids": ids, "feedback_mode": "ai", "ai_guidance": "Be brief"}, 200, nil)
	f.teacher.Call("GET", path, nil, 200, &qs)
	s := qs.Questions[1].Settings
	if s["feedback_mode"] != "ai" || s["ai_guidance"] != "Be brief" || s["evaluation_method"] != "llm" || qs.Questions[0].Settings["feedback_mode"] != nil {
		t.Fatalf("%+v", qs)
	}
	f.teacher.Call("POST", path+"/bulk", map[string]any{"action": "feedback", "ids": ids, "feedback_mode": ""}, 200, nil)
	f.teacher.Call("POST", path+"/bulk", map[string]any{"action": "feedback", "ids": ids, "feedback_mode": "loud"}, 422, nil)
	f.teacher.Call("GET", path, nil, 200, &qs)
	if s := qs.Questions[1].Settings; s["ai_guidance"] != "Be brief" {
		t.Fatalf("%+v", s)
	}
}
