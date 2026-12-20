package content_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
)

type groupSetFx struct {
	e        *apptest.Env
	teacher  *apptest.Client
	class    content.Classroom
	students []*apptest.Client
}

func newGroupSetFx(t *testing.T, n int) groupSetFx {
	t.Helper()
	f := groupSetFx{e: apptest.New(t)}
	f.teacher = f.e.NewUser(auth.RoleTeacher)
	f.teacher.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "C"}, 201, &f.class)
	for i := range n {
		c := f.e.NewUser(auth.RoleStudent)
		if _, err := f.e.App.Content.EnsureEnrolled(context.Background(), f.class.ID, c.User.ID, fmt.Sprintf("S%d", i)); err != nil {
			t.Fatal(err)
		}
		f.students = append(f.students, c)
	}
	return f
}

type groupsView struct {
	Groups []content.ClassGroup
	Sets   []content.GroupSet
}

func (f groupSetFx) make(body map[string]any, code int) content.GroupSet {
	var g content.GroupSet
	var out any
	if code == 201 {
		out = &g
	}
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/group-sets", body, code, out)
	return g
}

// view is the set's groups, and the set itself.
func (f groupSetFx) view(t *testing.T, id string) ([]content.ClassGroup, content.GroupSet) {
	t.Helper()
	var v groupsView
	f.teacher.Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/groups", nil, 200, &v)
	var gs []content.ClassGroup
	for _, g := range v.Groups {
		if g.SetID != nil && *g.SetID == id {
			gs = append(gs, g)
		}
	}
	for _, s := range v.Sets {
		if s.ID == id {
			return gs, s
		}
	}
	t.Fatalf("set %s not listed", id)
	return nil, content.GroupSet{}
}

func (f groupSetFx) step(id, phase string, minutes, code int) {
	f.teacher.Call("POST", "/api/teacher/group-sets/"+id+"/step", map[string]any{"phase": phase, "minutes": minutes}, code, nil)
}

func leaderOf(g content.ClassGroup) string {
	for _, p := range g.People {
		if p.Role == content.RoleLeader {
			return p.UserID
		}
	}
	return ""
}

// Students join by themselves, the rest are spread, and each group votes for
// its leader (D-187).
func TestGroupSetJoinAndVote(t *testing.T) {
	f := newGroupSetFx(t, 6)
	body := map[string]any{"name": "Field trip", "count": 2, "max_size": 3, "forming": "join", "join_minutes": 30, "leaders": "vote", "lead_minutes": 10}

	// What the form gets wrong.
	for _, bad := range []map[string]any{
		{"name": "", "count": 2, "forming": "join", "leaders": "none"},
		{"name": "X", "count": 1, "forming": "join", "leaders": "none"},
		{"name": "X", "count": 2, "forming": "luck", "leaders": "none"},
		{"name": "X", "count": 2, "forming": "join", "leaders": "vote"},                                        // no time to vote
		{"name": "X", "count": 2, "max_size": 2, "forming": "join", "leaders": "none"},                         // 6 students don't fit
		{"name": "X", "count": 2, "forming": "join", "leaders": "vote", "lead_minutes": 0},                     // too short
		{"name": "X", "count": 2, "forming": "join", "join_minutes": 99999, "leaders": "none"},                 // too long
		{"name": "X", "count": 2, "forming": "join", "leaders": "king", "lead_minutes": 5, "join_minutes": 10}, // no such way
	} {
		f.make(bad, 422)
	}
	f.e.NewUser(auth.RoleTeacher).Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/group-sets", body, 404, nil)

	set := f.make(body, 201)
	if set.Phase != content.PhaseJoining || set.Groups != 2 || set.Waiting != 6 || set.JoinUntil == nil {
		t.Fatalf("new set = %+v", set)
	}
	gs, _ := f.view(t, set.ID)
	a, b := gs[0], gs[1]
	if a.Name != "Field trip 1" || b.Name != "Field trip 2" {
		t.Fatalf("names = %s, %s", a.Name, b.Name)
	}

	// Choosing one group of the set at a time, while there's room.
	for i := range 3 {
		f.students[i].Call("POST", "/api/my/groups/"+a.ID, nil, 204, nil)
	}
	f.students[3].Call("POST", "/api/my/groups/"+a.ID, nil, 409, nil)
	f.students[3].Call("POST", "/api/my/groups/"+b.ID, nil, 204, nil)
	f.students[3].Call("DELETE", "/api/my/groups/"+b.ID, nil, 204, nil)
	f.students[3].Call("POST", "/api/my/groups/"+b.ID, nil, 204, nil)
	f.students[2].Call("POST", "/api/my/groups/"+b.ID, nil, 204, nil) // moves
	f.students[2].Call("POST", "/api/my/groups/"+a.ID, nil, 204, nil)

	// The student sees the set, and it doesn't count as a group they may choose.
	var mine content.MyGroupsView
	f.students[0].Call("GET", "/api/my/classrooms/"+f.class.ID+"/groups", nil, 200, &mine)
	if len(mine.Sets) != 1 || mine.Sets[0].GroupID == nil || *mine.Sets[0].GroupID != a.ID || mine.Chosen != 0 || mine.Policy.Open {
		t.Fatalf("student's view = %+v", mine)
	}
	// Those still to choose have it in their to-do.
	var work struct {
		Due []struct{ Kind, Detail string }
	}
	f.students[4].Call("GET", "/api/my/classrooms/"+f.class.ID+"/work", nil, 200, &work)
	if len(work.Due) != 1 || work.Due[0].Kind != "group_choice" {
		t.Fatalf("to do = %+v", work.Due)
	}
	// No vote yet.
	f.students[0].Call("POST", "/api/my/groups/"+a.ID+"/vote", map[string]any{"user_id": f.students[1].User.ID}, 409, nil)

	// Time up: the others are placed, and the groups vote.
	if _, err := f.e.Pool.Exec(t.Context(), `UPDATE content.group_sets SET join_until = now() - interval '1 second' WHERE id=$1`, set.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.e.App.Content.SettleGroupSets(t.Context(), ""); err != nil {
		t.Fatal(err)
	}
	gs, set = f.view(t, set.ID)
	if set.Phase != content.PhaseLeader || set.Waiting != 0 || set.LeadUntil == nil || len(gs[0].People) != 3 || len(gs[1].People) != 3 {
		t.Fatalf("after joining = %+v, %d and %d", set, len(gs[0].People), len(gs[1].People))
	}
	f.students[0].Call("DELETE", "/api/my/groups/"+a.ID, nil, 409, nil)
	f.step(set.ID, "joining", 0, 409) // a late click doesn't end the vote

	vote := func(i, j, code int) {
		f.students[i].Call("POST", "/api/my/groups/"+a.ID+"/vote", map[string]any{"user_id": f.students[j].User.ID}, code, nil)
	}
	vote(0, 2, 204)
	vote(0, 1, 204) // changed
	vote(1, 1, 204)
	vote(2, 0, 204)
	vote(3, 0, 403) // another group's
	vote(0, 3, 422)
	f.students[0].Call("GET", "/api/my/classrooms/"+f.class.ID+"/groups", nil, 200, &mine)
	if mine.Sets[0].Vote == nil || *mine.Sets[0].Vote != f.students[1].User.ID {
		t.Fatalf("their vote = %v", mine.Sets[0].Vote)
	}

	// More time, then the vote is ended: the most votes lead; nobody voted in the other, so chance does.
	f.step(set.ID, "leader", 60, 200)
	f.step(set.ID, "leader", 0, 200)
	gs, set = f.view(t, set.ID)
	if set.Phase != content.PhaseDone || leaderOf(gs[0]) != f.students[1].User.ID || leaderOf(gs[1]) == "" {
		t.Fatalf("after voting = %+v, leaders %q %q", set, leaderOf(gs[0]), leaderOf(gs[1]))
	}
	vote(0, 2, 409)
	f.step(set.ID, "leader", 0, 409)
}

// Spread at random; the teacher chooses leaders, or chance does in time (D-187).
func TestGroupSetRandomAndLeaders(t *testing.T) {
	f := newGroupSetFx(t, 5)

	set := f.make(map[string]any{"name": "Lab", "count": 2, "forming": "random", "leaders": "random"}, 201)
	gs, _ := f.view(t, set.ID)
	if set.Phase != content.PhaseDone || set.Waiting != 0 || len(gs[0].People)+len(gs[1].People) != 5 || leaderOf(gs[0]) == "" || leaderOf(gs[1]) == "" {
		t.Fatalf("random set = %+v %+v", set, gs)
	}

	set = f.make(map[string]any{"name": "Lab 2", "count": 2, "forming": "random", "leaders": "teacher"}, 201)
	gs, _ = f.view(t, set.ID)
	if gs[0].Name != "Lab 2 1" { // each purpose names its own groups
		t.Fatalf("second set's first group = %s", gs[0].Name)
	}
	if set.Phase != content.PhaseLeader || leaderOf(gs[0]) != "" {
		t.Fatalf("waiting for the teacher = %+v", set)
	}
	for _, g := range gs {
		f.teacher.Call("PUT", "/api/teacher/categories/"+g.ID+"/members/"+g.People[0].EnrolmentID+"/role", map[string]any{"role": "leader"}, 204, nil)
	}
	if _, set = f.view(t, set.ID); set.Phase != content.PhaseDone {
		t.Fatalf("every group has a leader, phase = %s", set.Phase)
	}

	// The teacher chose only one in time.
	set = f.make(map[string]any{"name": "Essay", "count": 2, "forming": "random", "leaders": "teacher", "lead_minutes": 5}, 201)
	gs, _ = f.view(t, set.ID)
	chosen := gs[0].People[0]
	f.teacher.Call("PUT", "/api/teacher/categories/"+gs[0].ID+"/members/"+chosen.EnrolmentID+"/role", map[string]any{"role": "leader"}, 204, nil)
	if _, err := f.e.Pool.Exec(t.Context(), `UPDATE content.group_sets SET lead_until = now() WHERE id=$1`, set.ID); err != nil {
		t.Fatal(err)
	}
	gs, set = f.view(t, set.ID)
	if set.Phase != content.PhaseDone || leaderOf(gs[0]) != chosen.UserID || leaderOf(gs[1]) == "" {
		t.Fatalf("after the time = %+v", set)
	}

	// The course's own groups aren't touched, nor do sets use up their number.
	var own content.Category
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/categories", map[string]any{"name": "Red"}, 201, &own)
	if own.SetID != nil {
		t.Fatal("a course's group in a set")
	}
	f.teacher.Call("DELETE", "/api/teacher/group-sets/"+set.ID, nil, 204, nil)
	f.teacher.Call("DELETE", "/api/teacher/group-sets/"+set.ID, nil, 404, nil)
}

// Sharing out (D-192): the purpose chosen, everyone afresh or only those in
// none of its groups.
func TestShareOut(t *testing.T) {
	f := newGroupSetFx(t, 6)
	base := "/api/teacher/classrooms/" + f.class.ID
	share := func(body map[string]any, code, want int) {
		t.Helper()
		var out struct{ Placed int }
		f.teacher.Call("POST", base+"/groups/share", body, code, &out)
		if code == 200 && out.Placed != want {
			t.Fatalf("placed %d, want %d", out.Placed, want)
		}
	}
	share(map[string]any{"who": "ungrouped"}, 422, 0) // no general groups
	f.make(map[string]any{"name": "Trip", "count": 2, "forming": "join", "leaders": "none"}, 201)
	lab := f.make(map[string]any{"name": "Lab", "count": 2, "forming": "manual"}, 201)
	share(map[string]any{"set_id": lab.ID, "who": "some"}, 422, 0)
	share(map[string]any{"set_id": f.class.ID, "who": "all"}, 422, 0)
	share(map[string]any{"set_id": lab.ID, "who": "ungrouped"}, 200, 6)
	gs, _ := f.view(t, lab.ID)
	if len(gs[0].People) != 3 || len(gs[1].People) != 3 {
		t.Fatalf("shared %d and %d", len(gs[0].People), len(gs[1].People))
	}
	share(map[string]any{"set_id": lab.ID, "who": "ungrouped"}, 200, 0) // everyone has one

	// Afresh, each leader staying: nobody is left out or twice in.
	lead := gs[1].People[0]
	f.teacher.Call("PUT", "/api/teacher/categories/"+gs[1].ID+"/members/"+lead.EnrolmentID+"/role", map[string]any{"role": "leader"}, 204, nil)
	share(map[string]any{"set_id": lab.ID, "who": "all", "keep_leaders": true, "balance": true}, 200, 5)
	gs, _ = f.view(t, lab.ID)
	seen := map[string]bool{}
	for _, g := range gs {
		for _, p := range g.People {
			seen[p.UserID] = true
		}
	}
	if leaderOf(gs[1]) != lead.UserID || len(seen) != 6 || len(gs[0].People) != 3 {
		t.Fatalf("afresh = %+v", gs)
	}
	share(map[string]any{"set_id": lab.ID, "who": "all"}, 200, 6)
	if gs, _ = f.view(t, lab.ID); leaderOf(gs[0])+leaderOf(gs[1]) != "" {
		t.Fatal("a leader stayed though nobody asked")
	}
	var v groupsView
	f.teacher.Call("GET", base+"/groups", nil, 200, &v)
	for _, s := range v.Sets {
		if s.Name == "Trip" {
			share(map[string]any{"set_id": s.ID, "who": "all"}, 409, 0) // still joining
		}
	}
}
