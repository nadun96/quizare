package auth_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
)

// An admin opens the platform as a teacher (D-186).
func TestAdminActsAsTeacher(t *testing.T) {
	e := apptest.New(t)
	admin, teacher, student := e.NewUser(auth.RoleAdmin), e.NewUser(auth.RoleTeacher), e.NewUser(auth.RoleStudent)
	var mine struct {
		ID string `json:"id"`
	}
	teacher.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "Biology"}, 201, &mine)

	act := func(id string) string { return "/api/admin/users/" + id + "/act" }
	// Only active teachers, and only by a full admin.
	admin.Call("POST", act(student.User.ID), nil, 400, nil)
	admin.Call("POST", act(admin.User.ID), nil, 400, nil)
	teacher.Call("POST", act(teacher.User.ID), nil, 403, nil)
	manager := e.NewUser(auth.RoleTeacher)
	makeManager(admin, manager, auth.FeatManageUsers, auth.FeatClasses)
	manager.Call("POST", act(teacher.User.ID), nil, 404, nil)

	admin.Call("GET", "/api/teacher/classrooms/"+mine.ID, nil, 403, nil)
	admin.Call("POST", act(teacher.User.ID), nil, 204, nil)
	u := me(admin)
	if u.ID != teacher.User.ID || u.Role != auth.RoleTeacher || u.Acting == nil || u.Acting.ID != admin.User.ID {
		t.Fatalf("me while acting = %+v", u)
	}
	// The teacher's pages work; the admin console is closed meanwhile.
	admin.Call("GET", "/api/teacher/classrooms/"+mine.ID, nil, 200, nil)
	admin.Call("GET", "/api/admin/users", nil, 403, nil)
	admin.Call("PATCH", "/api/teacher/classrooms/"+mine.ID, map[string]any{"name": "Biology 2"}, 200, nil)
	// The teacher's own account and mail stay theirs.
	for _, c := range [][2]string{
		{"PUT", "/api/auth/me/email"}, {"POST", "/api/auth/me/password"}, {"DELETE", "/api/auth/me"}, {"GET", "/api/auth/me/gender"},
		{"GET", "/api/my/inbox"}, {"GET", "/api/my/conversations"}, {"POST", "/api/teacher/llm-keys"}, {"GET", "/api/teacher/drive/connect"},
	} {
		admin.Call(c[0], c[1], map[string]any{}, 403, nil)
	}

	var n int
	if err := e.Pool.QueryRow(t.Context(), `SELECT count(*) FROM audit.events WHERE action='acting_request' AND actor_id=$1 AND actor_role='admin'
		AND details->>'acting_as'=$2 AND details->>'method'='PATCH'`, admin.User.ID, teacher.User.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("logged %d changes (%v), want 1", n, err)
	}

	admin.Call("POST", "/api/auth/acting/stop", nil, 204, nil)
	admin.Call("POST", "/api/auth/acting/stop", nil, 204, nil)
	if u := me(admin); u.ID != admin.User.ID || u.Acting != nil {
		t.Fatalf("me after stopping = %+v", u)
	}
	admin.Call("GET", "/api/admin/users", nil, 200, nil)
	if u := me(teacher); u.Acting != nil {
		t.Fatal("the teacher's own session changed")
	}

	// Suspending the teacher ends it at once, and they can't be opened again.
	other := e.NewUser(auth.RoleAdmin)
	admin.Call("POST", act(teacher.User.ID), nil, 204, nil)
	if me(admin).Acting == nil {
		t.Fatal("not acting")
	}
	other.Call("POST", "/api/admin/users/"+teacher.User.ID+"/status", map[string]any{"status": "suspended"}, 204, nil)
	if u := me(admin); u.ID != admin.User.ID {
		t.Fatalf("still acting as a suspended teacher: %+v", u)
	}
	admin.Call("POST", act(teacher.User.ID), nil, 400, nil)
}
