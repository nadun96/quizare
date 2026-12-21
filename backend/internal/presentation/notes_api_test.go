package presentation_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/presentation"
)

// Presenter notes are for the presentation's teachers only (D-200).
func TestPresenterNotes(t *testing.T) {
	f := setup(t)
	var p presentation.Presentation
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/presentations", map[string]any{"title": "Cells"}, 201, &p)
	path := "/api/teacher/presentations/" + p.ID
	f.teacher.Call("PUT", path+"/notes/1", map[string]string{"text": "too early"}, 404, nil)
	f.upload(t, p.ID, 3)

	const secret = "Ask who has seen one"
	f.teacher.Call("PUT", path+"/notes/1", map[string]string{"text": "  " + secret + "\r\nthen wait "}, 200, nil)
	f.teacher.Call("PUT", path+"/notes/3", map[string]string{"text": "Sum up"}, 200, nil)
	f.teacher.Call("PUT", path+"/notes/4", map[string]string{"text": "x"}, 404, nil)
	f.teacher.Call("PUT", path+"/notes/2", map[string]string{"text": strings.Repeat("x", 5001)}, 422, nil)
	read := func() []presentation.Note {
		var v struct{ Notes []presentation.Note }
		f.teacher.Call("GET", path+"/notes", nil, 200, &v)
		return v.Notes
	}
	if n := read(); len(n) != 2 || n[0].Text != secret+"\nthen wait" || n[1].N != 3 {
		t.Fatalf("notes = %+v", n)
	}

	// Another teacher and the students get nothing of it.
	other := f.e.NewUser(auth.RoleTeacher)
	other.Call("GET", path+"/notes", nil, 404, nil)
	other.Call("PUT", path+"/notes/1", map[string]string{"text": "mine"}, 404, nil)
	other.Call("PUT", path+"/notes/1", map[string]string{"text": ""}, 404, nil)
	s := f.student()
	s.Call("GET", path+"/notes", nil, 403, nil)
	f.teacher.Call("POST", path+"/status", map[string]string{"status": "published"}, 200, nil)
	f.teacher.Call("POST", path+"/live", nil, 200, nil)
	for _, u := range []string{"/open", "/live/join"} {
		var v json.RawMessage
		s.Call("POST", "/api/presentations/"+p.ID+u, nil, 200, &v)
		if strings.Contains(string(v), secret) {
			t.Fatalf("%s shows the notes", u)
		}
	}

	// A shorter file keeps them; an empty note deletes one, also past the end.
	f.upload(t, p.ID, 2)
	if n := read(); len(n) != 2 {
		t.Fatalf("after a new file: %+v", n)
	}
	f.teacher.Call("PUT", path+"/notes/3", map[string]string{"text": " "}, 200, nil)
	if n := read(); len(n) != 1 || n[0].N != 1 {
		t.Fatalf("after deleting: %+v", n)
	}
}
