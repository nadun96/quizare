package exam_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/ask"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/eval"
	"github.com/nadun96/quizplatform/internal/exam"
	"github.com/nadun96/quizplatform/internal/live"
	"github.com/nadun96/quizplatform/internal/platform/dbtest"
	"github.com/nadun96/quizplatform/internal/poll"
	"github.com/nadun96/quizplatform/internal/quiz"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

var png = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)

func num(v float64) *float64 { return &v }
func str(v string) *string   { return &v }

type item struct {
	q      map[string]any
	answer quiz.Response
	score  float64 // -1: waits for the teacher
}

func opts(texts ...string) []map[string]string {
	out := make([]map[string]string, len(texts))
	for i, t := range texts {
		out[i] = map[string]string{"text": t}
	}
	return out
}

// items has every one of the 20 types, with an answer and what it earns.
func items() []item {
	in := func(a ask.Answer) quiz.Response { return quiz.Response{Input: &a} }
	q := func(typ, text string, body, key map[string]any) map[string]any {
		m := map[string]any{"type": typ, "text": text, "points": 200, "body": body}
		if key != nil {
			m["key"] = key
		}
		return m
	}
	b := func(kv ...any) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	return []item{
		{q("SINGLE", "Capital?", b("options", opts("Paris", "Rome")), b("correct", []string{"o1"})), quiz.Response{Selected: []string{"o1"}}, 2},
		{q("MULTI", "Primes?", b("options", opts("2", "3", "4")), b("correct", []string{"o1", "o2"})), quiz.Response{Selected: []string{"o1"}}, 1},
		{q("MATCH", "Match", b("left", opts("a", "b"), "right", opts("1", "2")), b("pairs", map[string]string{"l1": "r1", "l2": "r2"})), quiz.Response{Pairs: map[string]string{"l1": "r1"}}, 1},
		{q("BLANK_OPT", "The [[1]] sky", b("options", opts("blue", "red")), b("blanks", map[string][]string{"1": {"o1"}})), quiz.Response{Blanks: map[string]string{"1": "o2"}}, 0},
		{q("BLANK_TEXT", "Water is [[1]]", b(), b("blanks", map[string][]string{"1": {"wet"}})), quiz.Response{Blanks: map[string]string{"1": "Wet"}}, 2},
		{q("DRAG", "Order", b("options", opts("x", "y")), b("order", []string{"o2", "o1"})), quiz.Response{Order: []string{"o2", "o1"}}, 2},
		{q("ESSAY", "Why?", b("max_words", 50), nil), quiz.Response{Text: "because"}, -1},
		{q("SHORT_TEXT", "Symbol of gold?", b(), b("accepted", []string{"Au"})), in(ask.Answer{Text: str(" au ")}), 2},
		{q("CODE", "Write a loop", b("language", "Go"), nil), in(ask.Answer{Text: str("for {}")}), -1},
		{q("NUMBER", "Pi?", b(), b("value", 3.14, "tolerance", 0.01)), in(ask.Answer{Number: num(3.145)}), 2},
		{q("SLIDER", "Half?", b("min", 0, "max", 10, "step", 1), b("value", 5)), in(ask.Answer{Number: num(6)}), 0},
		{q("DATE", "When?", b(), b("accepted", []string{"1948-02-04"})), in(ask.Answer{Date: "1948-02-04"}), 2},
		{q("TIME", "Noon?", b(), b("accepted", []string{"12:00"})), in(ask.Answer{Time: "12:00"}), 2},
		{q("RATING", "Rate", b("points", 5), nil), in(ask.Answer{Number: num(4)}), 2},
		{q("LIKERT", "Agree?", b("rows", opts("Fun")), nil), in(ask.Answer{Rows: map[string]string{"row1": "5"}}), 2},
		{q("MATRIX", "Grid", b("rows", opts("A"), "columns", opts("x", "y")), nil), in(ask.Answer{Rows: map[string]string{"row1": "col2"}}), 2},
		{q("WORD_CLOUD", "Words", b(), nil), in(ask.Answer{Words: []string{"Fun!"}}), 2},
		{q("FILE", "Your diagram", b("accept", []string{"image", "pdf"}, "max_mb", 1), nil), quiz.Response{}, -1},
		{q("AUDIO", "Say it", b("max_seconds", 20), nil), quiz.Response{}, -1},
		{q("VIDEO", "Show it", b("max_seconds", 20), nil), quiz.Response{}, -1},
	}
}

func topic(t *testing.T, c *apptest.Client) content.Topic {
	t.Helper()
	var cl content.Classroom
	c.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "C"}, 201, &cl)
	var m content.Module
	c.Call("POST", "/api/teacher/classrooms/"+cl.ID+"/modules", map[string]any{"name": "M"}, 201, &m)
	var tp content.Topic
	c.Call("POST", "/api/teacher/modules/"+m.ID+"/topics", map[string]any{"name": "T"}, 201, &tp)
	return tp
}

// upload sends a file answer and returns the saved reference.
func upload(t *testing.T, c *apptest.Client, attempt, question, name string, data []byte) (int, *ask.FileRef) {
	t.Helper()
	if c.Headers == nil {
		c.Headers = map[string]string{}
	}
	c.Headers["X-File-Name"] = url.QueryEscape(name)
	code, raw := c.Raw("POST", "/api/attempts/"+attempt+"/files/"+question, "application/octet-stream", data)
	delete(c.Headers, "X-File-Name")
	var out struct{ Value ask.Answer }
	_ = json.Unmarshal(raw, &out)
	return code, out.Value.File
}

// D-181: a poll with every question type, conducted as an exam.
func TestPollAsAnExam(t *testing.T) {
	e := apptest.New(t)
	teacher := e.NewUser(auth.RoleTeacher)
	tp := topic(t, teacher)
	var p poll.Poll
	teacher.Call("POST", "/api/teacher/polls", map[string]any{"title": "End of term"}, 201, &p)
	teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/exams", map[string]any{"topic_id": tp.ID}, 422, nil) // nothing in it
	all := items()
	for _, it := range all {
		teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/questions", it.q, 201, nil)
	}
	if len(all) != len(ask.AllTypes) {
		t.Fatalf("%d of %d types covered", len(all), len(ask.AllTypes))
	}
	teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/exams", map[string]any{}, 422, nil) // no topic
	e.NewUser(auth.RoleTeacher).Call("POST", "/api/teacher/polls/"+p.ID+"/exams", map[string]any{"topic_id": tp.ID}, 404, nil)

	var res exam.Result
	teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/exams", map[string]any{"topic_id": tp.ID, "title": "Final exam",
		"settings": map[string]any{"one_way_navigation": false, "quiz_time_limit_sec": 3600, "violation_policy": "invalidate"}}, 201, &res)
	if res.Quiz.Status != "ready" || res.Quiz.QuestionCount != 20 || res.Quiz.TotalMarks != 40 || res.Quiz.Title != "Final exam" {
		t.Fatalf("quiz: %+v", res.Quiz)
	}
	kinds := map[string]int{}
	for _, n := range res.Notes {
		kinds[n.Kind]++
	}
	if kinds["manual"] != 5 || kinds["any"] != 4 || kinds["partial"] != 0 {
		t.Fatalf("notes: %+v", res.Notes)
	}
	var list struct{ Exams []quiz.Quiz }
	teacher.Call("GET", "/api/teacher/polls/"+p.ID+"/exams", nil, 200, &list)
	if len(list.Exams) != 1 || list.Exams[0].ID != res.Quiz.ID {
		t.Fatalf("exams: %+v", list.Exams)
	}

	var sess live.Session
	teacher.Call("POST", "/api/teacher/quizzes/"+res.Quiz.ID+"/sessions", map[string]any{}, 201, &sess)
	student := e.NewUser(auth.RoleStudent)
	var st live.StudentState
	student.Call("POST", "/api/join/sessions/"+sess.JoinCode, map[string]string{}, 200, &st)
	att := "/api/attempts/" + st.AttemptID
	teacher.Call("POST", "/api/teacher/sessions/"+sess.ID+"/admit", map[string]any{"attempt_ids": []string{st.AttemptID}}, 200, nil)
	student.Call("POST", att+"/start", nil, 200, &st)
	var file *ask.FileRef
	for i, it := range all {
		student.Call("POST", att+"/goto", map[string]int{"index": i}, 200, &st)
		if string(st.Question.Type) != it.q["type"] {
			t.Fatalf("question %d is %s", i, st.Question.Type)
		}
		id := st.Question.ID
		if st.Question.Type.IsInput() && st.Question.Body.Input == nil {
			t.Fatalf("%s reached the student without its options", st.Question.Type)
		}
		if st.Question.Type.IsMedia() {
			name, data := "my diagram.png", png
			if st.Question.Type != quiz.File {
				name, data = "r.webm", append([]byte("\x1a\x45\xdf\xa3"), bytes.Repeat([]byte{1}, 40)...)
			}
			if code, _ := upload(t, student, st.AttemptID, id, "x.html", []byte("<html><script>1</script></html>")); code != 422 {
				t.Fatalf("a web page was accepted: %d", code)
			}
			code, ref := upload(t, student, st.AttemptID, id, name, data)
			if code != 200 || ref == nil || ref.Name != name {
				t.Fatalf("%s upload: %d %+v", st.Question.Type, code, ref)
			}
			// What the browser then saves: its name is taken from the upload.
			student.Call("PUT", att+"/answers/"+id, map[string]any{"seq": 5, "response": quiz.Response{Input: &ask.Answer{File: &ask.FileRef{ID: ref.ID, Name: "evil"}}}}, 200, nil)
			student.Call("PUT", att+"/answers/"+id, map[string]any{"seq": 6, "response": quiz.Response{Input: &ask.Answer{File: &ask.FileRef{ID: "nope"}}}}, 422, nil)
			if st.Question.Type == quiz.File {
				file = ref
			}
			continue
		}
		student.Call("PUT", att+"/answers/"+id, map[string]any{"seq": 1, "response": it.answer}, 200, nil)
	}
	student.Call("POST", att+"/goto", map[string]int{"index": 9}, 200, &st)
	student.Call("PUT", att+"/answers/"+st.Question.ID, map[string]any{"seq": 2, "response": map[string]any{"input": map[string]any{"rows": map[string]string{}}}}, 200, nil)
	student.Call("PUT", att+"/answers/"+st.Question.ID, map[string]any{"seq": 3, "response": all[9].answer}, 200, nil)

	// The file: the student's own and the teacher's, nobody else's.
	student.Call("POST", att+"/goto", map[string]int{"index": 17}, 200, &st)
	student.Call("POST", att+"/violations", map[string]any{"kind": "tab_hidden"}, 204, nil) // picking a file isn't leaving
	student.Call("GET", att, nil, 200, &st)
	if st.State != live.StateInProgress {
		t.Fatalf("choosing a file ended the attempt: %s", st.State)
	}
	mine, theirs := att, strings.Replace(att, "/api/", "/api/teacher/", 1)
	for _, x := range []struct {
		c    *apptest.Client
		base string
		want int
	}{{student, mine, 200}, {teacher, theirs, 200}, {e.NewUser(auth.RoleStudent), mine, 404}, {e.NewUser(auth.RoleTeacher), theirs, 404}} {
		want := x.want
		if code, h, _ := x.c.Get(x.base+"/files/"+file.ID, nil); code != want || want == 200 && !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
			t.Fatalf("file: %d, want %d", code, want)
		}
	}
	student.Call("POST", att+"/submit", nil, 200, &st)
	if code, _ := upload(t, student, st.AttemptID, st.AttemptID, "late.png", png); code != 409 {
		t.Fatalf("an upload after handing in: %d", code)
	}
	for _, raw := range e.TakeJobs("evaluate_attempt") {
		var a eval.EvaluateAttemptArgs
		json.Unmarshal(raw, &a)
		if err := e.App.Eval.EvaluateAttempt(context.Background(), a.AttemptID); err != nil {
			t.Fatal(err)
		}
	}
	var out struct{ Results []eval.AttemptResult }
	teacher.Call("GET", "/api/teacher/sessions/"+sess.ID+"/results", nil, 200, &out)
	marks := out.Results[0].Marks
	for i, it := range all {
		m := marks[i]
		switch {
		case it.score < 0 && m.Status != "needs_manual":
			t.Errorf("%s: %s, want it left to the teacher", m.Type, m.Status)
		case it.score >= 0 && (m.Score == nil || *m.Score != it.score):
			t.Errorf("%s: %v, want %g", m.Type, m.Score, it.score)
		}
	}
	if f := marks[17].Response.Input.File; f == nil || f.Name != "my diagram.png" {
		t.Fatalf("file answer: %+v", f)
	}
	teacher.Call("GET", "/api/teacher/sessions/"+sess.ID+"/analytics", nil, 200, nil)
}

// A key the poll left partly empty can't mark an exam: any answer counts, and the teacher is told.
func TestConvertKeys(t *testing.T) {
	ch := func(ids ...string) []ask.Choice {
		out := make([]ask.Choice, len(ids))
		for i, id := range ids {
			out[i] = ask.Choice{ID: id, Text: "text " + id}
		}
		return out
	}
	match := ask.Question{Type: ask.Match, Text: "m", Points: 50, Body: ask.Body{Left: ch("l1", "l2"), Right: ch("r1", "r2")}, Key: &ask.Key{Pairs: map[string]string{"l1": "r1"}}}
	q, n := exam.Convert(match, "Q1", 0)
	if n == nil || n.Kind != "partial" || !q.Key.Any || q.Marks != 0.5 {
		t.Fatalf("%+v %+v", q, n)
	}
	short := ask.Question{Type: ask.ShortText, Text: "s", Body: ask.Body{MaxLength: 200}}
	q, n = exam.Convert(short, "Q2", 3)
	if n == nil || n.Kind != "manual" || q.EvaluationMethod() != "llm" || q.Marks != 3 {
		t.Fatalf("%+v %+v", q, n)
	}
	for _, p := range []ask.Question{match, short, {Type: ask.Single, Text: "x", Body: ask.Body{Options: ch("o1", "o2")}}} {
		q, _ := exam.Convert(p, "Q3", 1)
		q.Normalise()
		if f := q.Validate(); len(f) > 0 {
			t.Errorf("%s: %v", p.Type, f)
		}
	}
}

// The quiz editor's own use of the shared types.
func TestQuizTakesPollTypes(t *testing.T) {
	e := apptest.New(t)
	teacher := e.NewUser(auth.RoleTeacher)
	tp := topic(t, teacher)
	var qz quiz.Quiz
	teacher.Call("POST", "/api/teacher/topics/"+tp.ID+"/quizzes", map[string]any{"title": "Q"}, 201, &qz)
	url := "/api/teacher/quizzes/" + qz.ID + "/questions"
	base := map[string]any{"code": "N1", "type": "NUMBER", "text": "2+2?", "marks": 1, "body": map[string]any{"input": map[string]any{"unit": "cm"}}}
	teacher.Call("POST", url, base, 422, nil) // a number needs its answer…
	base["key"] = map[string]any{"any": true}
	teacher.Call("POST", url, base, 201, nil) // …or to take any
	base["code"], base["key"] = "N2", map[string]any{"input": map[string]any{"value": 4}}
	base["settings"] = map[string]any{"ai_guidance": strings.Repeat("අ", 2000), "feedback_mode": "ai"}
	var q quiz.Question
	teacher.Call("POST", url, base, 201, &q)
	if q.Settings.AIGuidance == nil || *q.Key.Input.Value != 4 {
		t.Fatalf("%+v", q)
	}
	_, raw := teacher.Do("GET", "/api/teacher/quizzes/"+qz.ID+"/preview", nil)
	if strings.Contains(string(raw), `"value"`) || !strings.Contains(string(raw), `"unit":"cm"`) {
		t.Fatalf("preview: %s", raw)
	}
	_, raw = teacher.Raw("POST", url+"/import", "text/csv", []byte("question_code,type,question_text,options,correct_answer,marks\nF1,FILE,Upload,,,1\n"))
	if !strings.Contains(string(raw), "in the editor") {
		t.Fatalf("import: %s", raw)
	}
}
