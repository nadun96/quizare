package auth_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
)

type persona = auth.Persona

// D-201: a name for results, a username of one's own, an alias, an avatar.
func TestIdentity(t *testing.T) {
	e := apptest.New(t)
	reg := func(email, name, username string, want int) (*apptest.Client, string) {
		c := e.Client()
		code, body := c.Do("POST", "/api/auth/register", map[string]any{"email": email, "name": name, "username": username, "password": "password123", "role": "student"})
		if code != want {
			t.Fatalf("register %s: %d %s", email, code, body)
		}
		if code == 201 {
			_ = json.Unmarshal(body, &c.User)
		}
		return c, string(body)
	}
	me := func(c *apptest.Client) persona {
		var p persona
		c.Call("GET", "/api/auth/me/identity", nil, 200, &p)
		return p
	}

	// Everyone gets a username from their name; a second one is told apart.
	amaya, _ := reg("amaya@example.com", "Amaya  Silva", "", 201)
	twin, _ := reg("amaya2@example.com", "Amaya Silva", "", 201)
	sinhala, _ := reg("s@example.com", "අමායා", "", 201)
	if p := me(amaya); p.Username != "amaya.silva" || p.Alias != "" || p.Avatar != "" || len(p.Figures) == 0 {
		t.Fatalf("given: %+v", p)
	}
	if u := me(twin).Username; !strings.HasPrefix(u, "amaya.silva-") {
		t.Fatalf("second of the same name: %s", u)
	}
	if u := me(sinhala).Username; !strings.HasPrefix(u, "user-") {
		t.Fatalf("a name without Latin letters: %s", u)
	}
	// Choosing one while registering.
	reg("b@example.com", "Ben", "Ben.10", 201)
	for _, bad := range []string{"ben.10", "ab", "has space", "x@y.com", "admin1", ".dots."} {
		if _, body := reg("c@example.com", "Chen", bad, 422); !strings.Contains(body, `"username"`) {
			t.Fatalf("%q: %s", bad, body)
		}
	}
	if _, body := reg("b@example.com", "Ben", "", 422); !strings.Contains(body, `"email"`) {
		t.Fatalf("same email: %s", body)
	}

	// Changing the parts, one at a time.
	fig := me(amaya).Figures[0]
	var p persona
	amaya.Call("PUT", "/api/auth/me/identity", map[string]any{"username": "Amaya_S"}, 200, &p)
	amaya.Call("PUT", "/api/auth/me/identity", map[string]any{"alias": "  Night\u200b  Owl ", "figure": fig}, 200, &p)
	if p.Username != "amaya_s" || p.Alias != "Night Owl" || p.Figure != fig || p.Avatar != "e:"+fig {
		t.Fatalf("changed: %+v", p)
	}
	for field, v := range map[string]string{"username": "ben.10", "alias": "amaya  silva", "figure": "💣"} {
		if code, body := amaya.Do("PUT", "/api/auth/me/identity", map[string]any{field: v}); code != 422 || !strings.Contains(string(body), `"`+field+`"`) {
			t.Fatalf("%s %q: %s", field, v, body)
		}
	}
	// Keeping a given name with "-" and eight characters is fine.
	twin.Call("PUT", "/api/auth/me/identity", map[string]any{"username": me(twin).Username}, 200, nil)
	var u auth.User
	amaya.Call("GET", "/api/auth/me", nil, 200, &u)
	if u.Avatar != "e:"+fig {
		t.Fatalf("me.avatar = %q", u.Avatar)
	}
	if _, raw := amaya.Do("GET", "/api/my/data", nil); !strings.Contains(string(raw), "Night Owl") {
		t.Fatalf("my data leaves out the alias: %s", raw)
	}

	// Logging in by username, whatever its case; not with a wrong password.
	for name, want := range map[string]int{"Amaya_S": 200, "amaya@example.com": 200, "amaya.silva": 401, "nobody": 401} {
		if code, body := e.Client().Do("POST", "/api/auth/login", map[string]string{"email": name, "password": "password123"}); code != want {
			t.Fatalf("login as %s: %d %s", name, code, body)
		}
	}
	if code, _ := e.Client().Do("POST", "/api/auth/login", map[string]string{"email": "amaya_s", "password": "wrong-password"}); code != 401 {
		t.Fatalf("wrong password: %d", code)
	}

	// The admin finds people by username; a deleted account lets go of it.
	admin := e.NewUser(auth.RoleAdmin)
	_, raw := admin.Do("GET", "/api/admin/users?q=amaya_s", nil)
	if !strings.Contains(string(raw), `"username":"amaya_s"`) || strings.Contains(string(raw), "Night Owl") {
		t.Fatalf("admin search: %s", raw)
	}
	admin.Call("DELETE", "/api/admin/users/"+amaya.User.ID, nil, 204, nil)
	reg("new@example.com", "New", "amaya_s", 201)
}
