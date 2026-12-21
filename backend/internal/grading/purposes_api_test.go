package grading_test

import (
	"net/url"
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
)

// Groups under purposes (D-192): filled by hand, copied, moved, renamed,
// attached to topics, and used by later activities.
func TestGroupPurposes(t *testing.T) {
	e := apptest.New(t)
	teacher, other := e.NewUser(auth.RoleTeacher), e.NewUser(auth.RoleTeacher)
	var class, foreign content.Classroom
	teacher.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "C"}, 201, &class)
	other.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "D"}, 201, &foreign)
	topicIn := func(c *apptest.Client, classroom, name string) string {
		var m content.Module
		c.Call("POST", "/api/teacher/classrooms/"+classroom+"/modules", map[string]any{"name": "M"}, 201, &m)
		var tp content.Topic
		c.Call("POST", "/api/teacher/modules/"+m.ID+"/topics", map[string]any{"name": name}, 201, &tp)
		return tp.ID
	}
	plants, light, far := topicIn(teacher, class.ID, "Plants"), topicIn(teacher, class.ID, "Light"), topicIn(other, foreign.ID, "Far")
	var enrol []string
	var students []*apptest.Client
	for _, n := range []string{"S1", "S2"} {
		c := e.NewUser(auth.RoleStudent)
		en, err := e.App.Content.EnsureEnrolled(t.Context(), class.ID, c.User.ID, n)
		if err != nil {
			t.Fatal(err)
		}
		enrol, students = append(enrol, en.ID), append(students, c)
	}
	base := "/api/teacher/classrooms/" + class.ID
	set := func(body map[string]any, code int) content.GroupSet {
		var g content.GroupSet
		var out any
		if code == 201 {
			out = &g
		}
		teacher.Call("POST", base+"/group-sets", body, code, out)
		return g
	}
	category := func(body map[string]any, code int) content.Category {
		var c content.Category
		var out any
		if code == 201 {
			out = &c
		}
		teacher.Call("POST", base+"/categories", body, code, out)
		return c
	}
	groups := func() map[string][]content.ClassGroup { // by purpose, "" the general ones
		var v struct{ Groups []content.ClassGroup }
		teacher.Call("GET", base+"/groups", nil, 200, &v)
		out := map[string][]content.ClassGroup{}
		for _, g := range v.Groups {
			k := ""
			if g.SetID != nil {
				k = *g.SetID
			}
			out[k] = append(out[k], g)
		}
		return out
	}

	// Filled by hand: ready at once, nobody placed, empty if wanted.
	lab := set(map[string]any{"name": "Lab work", "forming": "manual", "count": 0, "topic_ids": []string{plants}}, 201)
	if lab.Phase != content.PhaseDone || lab.Groups != 0 || lab.Waiting != 2 || len(lab.Topics) != 1 || lab.Topics[0].Name != "Plants" {
		t.Fatalf("lab = %+v", lab)
	}
	set(map[string]any{"name": "lab WORK", "forming": "manual"}, 422)
	set(map[string]any{"name": "X", "forming": "manual", "topic_ids": []string{far}}, 422) // another course's topic
	set(map[string]any{"name": "X", "forming": "manual", "count": 51}, 422)
	set(map[string]any{"name": "X", "forming": "copy"}, 422) // nothing to copy yet

	// Names are unique within a purpose only.
	lions := category(map[string]any{"name": "Lions", "figure": "🦁"}, 201)
	labLions := category(map[string]any{"name": "Lions", "set_id": lab.ID}, 201)
	category(map[string]any{"name": "LIONS", "set_id": lab.ID}, 409)
	category(map[string]any{"name": "Y", "set_id": foreign.ID}, 422)
	if labLions.SetID == nil || *labLions.SetID != lab.ID || lions.SetID != nil {
		t.Fatalf("purposes = %v %v", labLions.SetID, lions.SetID)
	}
	teacher.Call("POST", "/api/teacher/categories/"+lions.ID+"/members", map[string]any{"enrolment_ids": enrol, "assigned": true}, 200, nil)
	teacher.Call("PUT", "/api/teacher/categories/"+lions.ID+"/members/"+enrol[1]+"/role", map[string]any{"role": "leader"}, 204, nil)

	// Copied: the same people and leaders, their own groups from then on.
	trip := set(map[string]any{"name": "Trip", "forming": "copy", "copy_of": ""}, 201)
	gs := groups()
	if len(gs[trip.ID]) != 1 || gs[trip.ID][0].Name != "Lions" || gs[trip.ID][0].Figure != "🦁" || len(gs[trip.ID][0].People) != 2 || gs[trip.ID][0].People[0].Role != content.RoleLeader || trip.Waiting != 0 {
		t.Fatalf("copied = %+v", gs[trip.ID])
	}
	teacher.Call("POST", "/api/teacher/categories/"+gs[trip.ID][0].ID+"/members", map[string]any{"enrolment_ids": enrol[:1], "assigned": false}, 200, nil)
	if gs = groups(); len(gs[""][0].People) != 2 || len(gs[trip.ID][0].People) != 1 {
		t.Fatal("a copy changed the groups it came from")
	}

	// Renamed, and attached to other topics; what's left out stays.
	var g content.GroupSet
	teacher.Call("PATCH", "/api/teacher/group-sets/"+lab.ID, map[string]any{"name": "Practicals"}, 200, &g)
	if g.Name != "Practicals" || len(g.Topics) != 1 {
		t.Fatalf("renamed = %+v", g)
	}
	teacher.Call("PATCH", "/api/teacher/group-sets/"+lab.ID, map[string]any{"topic_ids": []string{plants, light}}, 200, &g)
	if g.Name != "Practicals" || len(g.Topics) != 2 {
		t.Fatalf("attached = %+v", g)
	}
	teacher.Call("PATCH", "/api/teacher/group-sets/"+lab.ID, map[string]any{"name": "trip"}, 422, nil)
	teacher.Call("PATCH", "/api/teacher/group-sets/"+lab.ID, map[string]any{"topic_ids": []string{far}}, 422, nil)
	other.Call("PATCH", "/api/teacher/group-sets/"+lab.ID, map[string]any{"name": "Mine"}, 404, nil)
	teacher.Call("DELETE", "/api/teacher/topics/"+light+"?confirm="+url.QueryEscape("Light"), nil, 204, nil)

	// Moved under a purpose, and back; not where its name is taken.
	teacher.Call("PATCH", "/api/teacher/categories/"+lions.ID, map[string]any{"set_id": lab.ID}, 409, nil)
	tigers := category(map[string]any{"name": "Tigers"}, 201)
	teacher.Call("PATCH", "/api/teacher/categories/"+tigers.ID, map[string]any{"set_id": foreign.ID}, 422, nil)
	teacher.Call("PATCH", "/api/teacher/categories/"+tigers.ID, map[string]any{"set_id": lab.ID}, 200, nil)
	if gs = groups(); len(gs[lab.ID]) != 2 || len(gs[""]) != 1 {
		t.Fatalf("moved = %+v", gs)
	}
	teacher.Call("PATCH", "/api/teacher/categories/"+tigers.ID, map[string]any{"name": "Cats"}, 200, nil) // stays put
	if gs = groups(); len(gs[lab.ID]) != 2 {
		t.Fatal("renaming a group moved it")
	}

	// Used again by two activities; once marked, a group can't leave.
	var marked struct{ ID string }
	for _, title := range []string{"Poster", "Model"} {
		teacher.Call("POST", "/api/teacher/topics/"+plants+"/offline-assignments", map[string]any{"title": title, "max_marks": 10, "mode": "group", "group_set_id": lab.ID}, 201, &marked)
	}
	teacher.Call("PUT", "/api/teacher/offline-assignments/"+marked.ID+"/marks", map[string]any{"groups": []map[string]any{{"group_id": tigers.ID, "score": 8}}}, 200, nil)
	teacher.Call("PATCH", "/api/teacher/categories/"+tigers.ID, map[string]any{"set_id": ""}, 409, nil)
	teacher.Call("PATCH", "/api/teacher/categories/"+labLions.ID, map[string]any{"name": "Pumas", "set_id": ""}, 200, nil)
	teacher.Call("DELETE", "/api/teacher/group-sets/"+lab.ID, nil, 409, nil)
	var list struct{ Sets []content.GroupSet }
	teacher.Call("GET", base+"/group-sets", nil, 200, &list)
	for _, x := range list.Sets {
		if x.ID == lab.ID && (x.Uses != 2 || len(x.Topics) != 1) {
			t.Fatalf("uses = %d, topics = %v", x.Uses, x.Topics)
		}
	}

	// The course's list says which purpose each group is for, general ones first.
	var cats struct{ Categories []content.Category }
	teacher.Call("GET", base+"/categories", nil, 200, &cats)
	if n := len(cats.Categories); cats.Categories[0].Purpose != "" || cats.Categories[n-1].Purpose != "Trip" {
		t.Fatalf("categories = %+v", cats.Categories)
	}

	// Students see what each group is for.
	var mine struct{ Groups []content.GroupOfMine }
	students[1].Call("GET", "/api/my/groups", nil, 200, &mine)
	if len(mine.Groups) != 2 || mine.Groups[0].Purpose != "" || mine.Groups[1].Purpose != "Trip" {
		t.Fatalf("mine = %+v", mine.Groups)
	}
}
