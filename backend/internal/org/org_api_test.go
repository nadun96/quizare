package org_test

import (
	"context"
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/org"
	"github.com/nadun96/quizplatform/internal/platform/dbtest"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

type idOut struct{ ID string }

// D-171: admins keep University → Faculty → Department → Batch; students
// are put in a batch; a batch linked to a course enrols its students, and
// later members follow.
func TestOrganisation(t *testing.T) {
	e := apptest.New(t)
	ctx := context.Background()
	admin := e.NewUser(auth.RoleAdmin)
	teacher := e.NewUser(auth.RoleTeacher)
	amaya, ben, chen := e.NewUser(auth.RoleStudent), e.NewUser(auth.RoleStudent), e.NewUser(auth.RoleStudent)

	// Only admins.
	teacher.Call("POST", "/api/admin/org/universities", map[string]string{"name": "X"}, 403, nil)
	admin.Call("POST", "/api/admin/org/universities", map[string]string{"name": " "}, 422, nil)
	var uni, fac, dep, bat idOut
	admin.Call("POST", "/api/admin/org/universities", map[string]string{"name": "Rajarata University", "short_name": "RUSL"}, 201, &uni)
	admin.Call("POST", "/api/admin/org/universities", map[string]string{"name": "rajarata  university"}, 422, nil) // taken
	admin.Call("POST", "/api/admin/org/universities/"+uni.ID+"/faculties", map[string]string{"name": "Management Studies"}, 201, &fac)
	admin.Call("POST", "/api/admin/org/faculties/"+fac.ID+"/departments", map[string]string{"name": "Information Systems"}, 201, &dep)
	admin.Call("POST", "/api/admin/org/departments/"+dep.ID+"/batches", map[string]any{"name": "2023/24", "intake_year": 1800}, 422, nil)
	admin.Call("POST", "/api/admin/org/departments/"+dep.ID+"/batches", map[string]any{"name": "2023/24", "intake_year": 2023}, 201, &bat)
	admin.Call("POST", "/api/admin/org/universities/"+uni.ID+"/departments", map[string]string{"name": "Skips a level"}, 404, nil)
	admin.Call("POST", "/api/admin/org/departments/00000000-0000-0000-0000-000000000000/batches", map[string]string{"name": "Lost"}, 404, nil)

	// A course linked to the batch before anyone is in it.
	var c content.Classroom
	teacher.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "Databases"}, 201, &c)
	var refs struct{ Batches []org.BatchRef }
	teacher.Call("GET", "/api/teacher/batches", nil, 200, &refs)
	if len(refs.Batches) != 1 || refs.Batches[0].Path != "RUSL · Management Studies · Information Systems" {
		t.Fatalf("batches = %+v", refs.Batches)
	}
	stranger := e.NewUser(auth.RoleTeacher)
	stranger.Call("PUT", "/api/teacher/classrooms/"+c.ID+"/batches/"+bat.ID, nil, 404, nil)
	teacher.Call("PUT", "/api/teacher/classrooms/"+c.ID+"/batches/00000000-0000-0000-0000-000000000000", nil, 422, nil)
	teacher.Call("PUT", "/api/teacher/classrooms/"+c.ID+"/batches/"+bat.ID, nil, 204, nil)

	// Students into the batch by email: enrolled in its course at once.
	var add org.BatchAdd
	admin.Call("POST", "/api/admin/org/batches/"+bat.ID+"/members", map[string]string{"emails": amaya.User.Email + "\n" + ben.User.Email + ", nobody@example.com; " + teacher.User.Email}, 200, &add)
	if add.Added != 2 || len(add.Missing) != 2 {
		t.Fatalf("add = %+v", add)
	}
	active := func(u *apptest.Client) string {
		var st string
		_ = e.Pool.QueryRow(ctx, `SELECT status FROM content.enrolments WHERE classroom_id = $1 AND user_id = $2`, c.ID, u.User.ID).Scan(&st)
		return st
	}
	if active(amaya) != "active" || active(ben) != "active" {
		t.Fatalf("enrolments: %q %q", active(amaya), active(ben))
	}
	// A student put in the batch by hand follows too; a teacher can't be in one.
	admin.Call("PUT", "/api/admin/org/users/"+teacher.User.ID, map[string]any{"batch_id": bat.ID}, 422, nil)
	admin.Call("PUT", "/api/admin/org/users/"+teacher.User.ID, map[string]any{"department_id": dep.ID}, 204, nil)
	admin.Call("PUT", "/api/admin/org/users/"+chen.User.ID, map[string]any{"batch_id": bat.ID}, 204, nil)
	if active(chen) != "active" {
		t.Fatalf("Chen: %q", active(chen))
	}
	var pl org.Placement
	admin.Call("GET", "/api/admin/org/users/"+chen.User.ID, nil, 200, &pl)
	if pl.BatchID == nil || *pl.BatchID != bat.ID || pl.DepartmentID == nil || *pl.DepartmentID != dep.ID {
		t.Fatalf("Chen is at %+v", pl)
	}
	var mine org.Mine
	chen.Call("GET", "/api/my/org", nil, 200, &mine)
	if mine.University != "Rajarata University" || mine.Batch != "2023/24" || mine.Department != "Information Systems" {
		t.Fatalf("Chen's place = %+v", mine)
	}

	// A student the teacher removed stays out when the batch is linked again.
	if _, err := e.Pool.Exec(ctx, `UPDATE content.enrolments SET status = 'removed' WHERE classroom_id = $1 AND user_id = $2`, c.ID, ben.User.ID); err != nil {
		t.Fatal(err)
	}
	teacher.Call("DELETE", "/api/teacher/classrooms/"+c.ID+"/batches/"+bat.ID, nil, 204, nil)
	teacher.Call("PUT", "/api/teacher/classrooms/"+c.ID+"/batches/"+bat.ID, nil, 204, nil)
	if active(ben) != "removed" || active(amaya) != "active" {
		t.Fatalf("after relinking: Ben %q, Amaya %q", active(ben), active(amaya))
	}

	// The tree, with its counts.
	var tree struct{ Universities []org.University }
	admin.Call("GET", "/api/admin/org", nil, 200, &tree)
	d := tree.Universities[0].Faculties[0].Departments[0]
	if d.People != 4 || len(d.Batches) != 1 || d.Batches[0].Students != 3 || d.Batches[0].Courses != 1 {
		t.Fatalf("department = %+v", d)
	}
	admin.Call("PATCH", "/api/admin/org/batches/"+bat.ID, map[string]any{"name": "Batch 2023", "intake_year": 2023}, 204, nil)
	var members struct{ Members []org.Member }
	admin.Call("GET", "/api/admin/org/batches/"+bat.ID+"/members", nil, 200, &members)
	if len(members.Members) != 3 {
		t.Fatalf("members = %+v", members.Members)
	}

	// Deleting the university takes the tree; people and enrolments stay.
	admin.Call("DELETE", "/api/admin/org/universities/"+uni.ID, nil, 204, nil)
	chen.Call("GET", "/api/my/org", nil, 200, &mine)
	if mine.Batch != "" || active(chen) != "active" {
		t.Fatalf("after delete: %+v, %q", mine, active(chen))
	}
}
