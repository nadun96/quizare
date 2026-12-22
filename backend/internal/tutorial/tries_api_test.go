package tutorial_test

import (
	"testing"
	"time"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/dashboard"
	"github.com/nadun96/quizplatform/internal/grading"
	"github.com/nadun96/quizplatform/internal/tutorial"
)

// oneQuestion publishes a tutorial of one page with Q1 (1 mark) and Q2 (1 mark).
func (f *fx) oneQuestion(t *testing.T, settings map[string]any) (tutorial.Tutorial, map[string]string) {
	t.Helper()
	tu, qs := f.tutorial(t, "Practice")
	f.page(t, tu.ID, map[string]any{"title": "Ask", "question_ids": []string{qs["Q1"].ID, qs["Q2"].ID}})
	if settings != nil {
		f.teacher.Call("PUT", "/api/teacher/tutorials/"+tu.ID, settings, 200, &tu)
	}
	f.teacher.Call("POST", "/api/teacher/tutorials/"+tu.ID+"/status", map[string]any{"status": "published"}, 200, &tu)
	return tu, map[string]string{"Q1": qs["Q1"].ID, "Q2": qs["Q2"].ID}
}

// work answers the page (right: how many of the two are right) and finishes.
func work(t *testing.T, s *apptest.Client, id string, qs map[string]string, right int) tutorial.RunView {
	t.Helper()
	var v tutorial.RunView
	s.Call("POST", "/api/tutorials/"+id+"/open", nil, 200, fresh(&v))
	a, b := "o2", "o2"
	if right > 0 {
		a = "o1"
	}
	if right > 1 {
		b = "o1"
	}
	s.Call("POST", "/api/tutorials/"+id+"/answers", map[string]any{"page": 0, "responses": map[string]any{qs["Q1"]: pick(a), qs["Q2"]: pick(b)}}, 200, fresh(&v))
	s.Call("POST", "/api/tutorials/"+id+"/finish", nil, 200, fresh(&v))
	return v
}

// A student who finished a tutorial works through it again while tries are left.
func TestTutorialTries(t *testing.T) {
	f := setup(t)
	if c := code(t, f.teacher, "POST", "/api/teacher/topics/"+f.topic.ID+"/tutorials", map[string]any{"title": "x"}, 201); c != "" {
		t.Fatal(c)
	}
	tu, qs := f.oneQuestion(t, map[string]any{"tries": 2, "tries_count": "average"})
	if tu.Tries != 2 || tu.TriesCount != "average" {
		t.Fatalf("tutorial = %+v", tu)
	}
	if c := code(t, f.teacher, "PUT", "/api/teacher/tutorials/"+tu.ID, map[string]any{"tries": 51}, 422); c != "tries" {
		t.Fatal(c)
	}
	s := f.student(t)
	v := work(t, s, tu.ID, qs, 1)
	if !v.Finished || !v.CanRetry || v.Try != 1 || v.Tries != 2 || v.TriesCount != "average" {
		t.Fatalf("first try = %+v", v)
	}
	s.Call("POST", "/api/tutorials/"+tu.ID+"/retry", nil, 200, fresh(&v))
	if v.Finished || v.Try != 2 || v.Current != 0 || v.Page == nil || v.Page.Questions[0].Checked {
		t.Fatalf("second try = %+v", v)
	}
	if c := code(t, s, "POST", "/api/tutorials/"+tu.ID+"/retry", nil, 409); c != "not_finished" {
		t.Fatal(c)
	}
	v = work(t, s, tu.ID, qs, 2)
	if v.CanRetry || v.Try != 2 {
		t.Fatalf("last try = %+v", v)
	}
	if c := code(t, s, "POST", "/api/tutorials/"+tu.ID+"/retry", nil, 409); c != "no_tries_left" {
		t.Fatal(c)
	}
	var p tutorial.Progress
	f.teacher.Call("GET", "/api/teacher/tutorials/"+tu.ID+"/progress", nil, 200, &p)
	if len(p.Students) != 1 {
		t.Fatalf("listed %d times", len(p.Students))
	}
	var mine struct{ Tutorials []tutorial.MyTutorial }
	s.Call("GET", "/api/my/tutorials", nil, 200, &mine)
	if n := len(mine.Tutorials); n != 1 || !mine.Tutorials[0].Finished {
		t.Fatalf("mine = %+v", mine.Tutorials)
	}

	// Past its due date: no new try.
	late, lqs := f.oneQuestion(t, map[string]any{"tries": 0})
	s2 := f.student(t)
	work(t, s2, late.ID, lqs, 1)
	f.teacher.Call("PUT", "/api/teacher/tutorials/"+late.ID, map[string]any{"due_at": time.Now().Add(-time.Hour)}, 200, nil)
	if c := code(t, s2, "POST", "/api/tutorials/"+late.ID+"/retry", nil, 409); c != "tutorial_past_due" {
		t.Fatal(c)
	}

	// A course's tries setting is the default for its new tutorials.
	var c content.Classroom
	f.teacher.Call("PATCH", "/api/teacher/classrooms/"+f.class.ID, map[string]any{"settings": map[string]any{"tries": 0, "tries_count": "latest"}}, 200, &c)
	var fresh2 tutorial.Tutorial
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/tutorials", map[string]any{"title": "New"}, 201, &fresh2)
	if fresh2.Tries != 0 || fresh2.TriesCount != "latest" {
		t.Fatalf("defaults = %d %q", fresh2.Tries, fresh2.TriesCount)
	}
}

// The tutorial's mark follows which try counts, in Results and on the
// student's course page.
func TestTutorialCountedMark(t *testing.T) {
	f := setup(t)
	tu, qs := f.oneQuestion(t, map[string]any{"tries": 0, "tries_count": "average"})
	s := f.student(t)
	work(t, s, tu.ID, qs, 1) // 1 mark
	s.Call("POST", "/api/tutorials/"+tu.ID+"/retry", nil, 200, nil)
	work(t, s, tu.ID, qs, 2) // 2 marks: the average is 1.5

	var r grading.ClassReport
	f.teacher.Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/class-report", nil, 200, &r)
	var item *grading.ReportItem
	for i := range r.Items {
		if r.Items[i].ID == tu.ID {
			item = &r.Items[i]
		}
	}
	if item == nil || item.Pick != grading.PickAverage || len(r.Students) != 1 || r.Students[0].Marks["tutorial:"+tu.ID].Score != 1.5 {
		t.Fatalf("report item = %+v students = %+v", item, r.Students)
	}

	var w dashboard.ClassroomWork
	s.Call("GET", "/api/my/classrooms/"+f.class.ID+"/work", nil, 200, &w)
	n := 0
	for _, d := range w.Completed {
		if d.ID != tu.ID {
			continue
		}
		n++
		if d.Tries != 2 || d.TriesCount != "average" || d.Score == nil || *d.Score != 1.5 {
			t.Fatalf("course page = %+v", d)
		}
	}
	if n != 1 {
		t.Fatalf("%d rows for one tutorial", n)
	}
}
