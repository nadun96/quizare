package meet_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/meet"
	"github.com/nadun96/quizplatform/internal/poll"
)

// D-169: polls and meetings look like cartoons or classic. New ones follow
// the teacher's activity_look setting (cartoon unless changed); each can be
// changed afterwards, and the people in it see the look.
func TestActivityLooks(t *testing.T) {
	e := apptest.New(t)
	teacher := e.NewUser(auth.RoleTeacher)
	other := e.NewUser(auth.RoleTeacher)

	// Cartoon by default.
	var p poll.Poll
	teacher.Call("POST", "/api/teacher/polls", map[string]any{"title": "Warm-up"}, 201, &p)
	m := create(t, teacher, map[string]any{"title": "Catch-up"})
	if p.Look != "cartoon" || m.Look != "cartoon" {
		t.Fatalf("defaults: poll %q, meeting %q", p.Look, m.Look)
	}

	// The teacher's setting: classic.
	teacher.Call("PUT", "/api/teacher/settings", map[string]any{"activity_look": "plain"}, 422, nil)
	teacher.Call("PUT", "/api/teacher/settings", map[string]any{"activity_look": "classic"}, 200, nil)
	var p2 poll.Poll
	teacher.Call("POST", "/api/teacher/polls", map[string]any{"title": "Exit ticket"}, 201, &p2)
	m2 := create(t, teacher, map[string]any{"title": "Office hours"})
	if p2.Look != "classic" || m2.Look != "classic" {
		t.Fatalf("after the setting: poll %q, meeting %q", p2.Look, m2.Look)
	}
	// Asked for, whatever the setting; checked.
	teacher.Call("POST", "/api/teacher/meetings", map[string]any{"title": "X", "look": "neon"}, 422, nil)
	m3 := create(t, teacher, map[string]any{"title": "Party", "look": "cartoon"})
	if m3.Look != "cartoon" {
		t.Fatalf("asked cartoon, got %q", m3.Look)
	}

	// A poll's look is one of its settings; leaving it out keeps it.
	set := func(look string, want int) poll.Poll {
		t.Helper()
		var out poll.Poll
		st := p2.Settings
		st.Look = look
		teacher.Call("PUT", "/api/teacher/polls/"+p2.ID, map[string]any{"settings": st}, want, &out)
		return out
	}
	set("neon", 422)
	if got := set("cartoon", 200); got.Look != "cartoon" {
		t.Fatalf("changed to %q", got.Look)
	}
	if got := set("", 200); got.Look != "cartoon" {
		t.Fatalf("left out: %q", got.Look)
	}
	teacher.Call("POST", "/api/teacher/polls/"+p2.ID+"/questions", map[string]any{"type": "SINGLE", "text": "Ready?", "body": map[string]any{"options": []map[string]string{{"text": "Yes"}, {"text": "No"}}}}, 201, nil)
	teacher.Call("POST", "/api/teacher/polls/"+p2.ID+"/status", map[string]any{"status": "open"}, 200, nil)
	var pub poll.PublicPoll
	other.Call("GET", "/api/polls/"+p2.JoinCode, nil, 200, &pub)
	if pub.Look != "cartoon" {
		t.Fatalf("participants see %q", pub.Look)
	}

	// A meeting's host changes its look.
	var changed meet.Meeting
	other.Call("PUT", "/api/teacher/meetings/"+m2.ID+"/look", map[string]string{"look": "cartoon"}, 404, nil)
	teacher.Call("PUT", "/api/teacher/meetings/"+m2.ID+"/look", map[string]string{"look": "neon"}, 422, nil)
	teacher.Call("PUT", "/api/teacher/meetings/"+m2.ID+"/look", map[string]string{"look": "cartoon"}, 200, &changed)
	if changed.Look != "cartoon" {
		t.Fatalf("meeting look %q", changed.Look)
	}
	var acc meet.Access
	teacher.Call("GET", "/api/meetings/"+m2.Code, nil, 200, &acc)
	if acc.Meeting.Look != "cartoon" {
		t.Fatalf("joiners see %q", acc.Meeting.Look)
	}
}
