package poll_test

import (
	"strings"
	"testing"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/poll"
)

// D-201: on a board without names, someone answering under their account
// appears by their alias and avatar, unless they type a nickname or the
// teacher clears it.
func TestAliasOnTheLeaderboard(t *testing.T) {
	st := scored("self", "after_answer", "everyone", false)
	st["identity"] = "identified"
	f := setup(t, st, keyed(singleQ, map[string]any{"correct": []string{"o2"}}))
	a, b := f.e.NewUser(auth.RoleStudent), f.e.NewUser(auth.RoleStudent)
	fig := auth.Figures[0]
	a.Call("PUT", "/api/auth/me/identity", map[string]string{"alias": "Night Owl", "figure": fig}, 200, nil)
	url := "/api/polls/" + f.poll.JoinCode
	a.Call("POST", url+"/join", map[string]any{}, 200, nil)
	b.Call("POST", url+"/join", map[string]any{}, 200, nil)
	board := func() []poll.Rank { return f.results().Leaderboard }
	seen := func() string { _, raw := b.Do("GET", url, nil); return string(raw) }
	if l := board(); l[0].Name != "Night Owl" || l[0].Figure != fig || l[0].RealName != a.User.Name || l[1].Name != "Participant 2" {
		t.Fatalf("alias: %+v", l)
	}
	if s := seen(); !strings.Contains(s, "Night Owl") || strings.Contains(s, a.User.Name) {
		t.Fatalf("others see: %s", s)
	}
	pid := board()[0].ParticipantID
	f.teacher.Call("POST", "/api/teacher/polls/"+f.poll.ID+"/moderation", map[string]any{"participant_id": pid, "nickname": ""}, 204, nil)
	if l := board(); l[0].Name != "Participant 1" {
		t.Fatalf("cleared by the teacher: %+v", l)
	}
	a.Call("POST", url+"/join", map[string]any{"nickname": "Owlet"}, 200, nil)
	if l := board(); l[0].Name != "Owlet" {
		t.Fatalf("typed: %+v", l)
	}
}
