package tutor_test

import (
	"testing"

	"github.com/nadun96/quizplatform/tutoring/internal/tutor"
)

// D-169: a session looks classic or like a cartoon: as asked, else the
// teacher's setting on the platform, else classic; its lead changes it.
func TestSessionLook(t *testing.T) {
	f := setup(t, "auto")
	if f.sess.Look != "classic" {
		t.Fatalf("no setting: %q", f.sess.Look)
	}
	f.e.Platform.Looks[f.teacher.ID] = "cartoon"
	var s tutor.Session
	f.teacher.Call("POST", "/api/sessions", map[string]any{"classroom_id": f.classroom, "title": "Fun"}, 201, &s)
	if s.Look != "cartoon" {
		t.Fatalf("teacher's setting: %q", s.Look)
	}
	f.teacher.Call("POST", "/api/sessions", map[string]any{"classroom_id": f.classroom, "title": "Plain", "look": "classic"}, 201, &s)
	if s.Look != "classic" {
		t.Fatalf("asked classic: %q", s.Look)
	}
	f.teacher.Call("POST", "/api/sessions", map[string]any{"classroom_id": f.classroom, "title": "X", "look": "neon"}, 422, nil)

	f.teacher.Call("PUT", f.path("/settings"), map[string]any{"look": "neon"}, 422, nil)
	student := f.student("Amaya")
	f.join(student, 200)
	student.Call("PUT", f.path("/settings"), map[string]any{"look": "cartoon"}, 404, nil)
	f.teacher.Call("PUT", f.path("/settings"), map[string]any{"look": "cartoon"}, 204, nil)
	var v tutor.View
	student.Call("GET", f.path("/"), nil, 200, &v)
	if v.Session.Look != "cartoon" {
		t.Fatalf("students see %q", v.Session.Look)
	}
}
