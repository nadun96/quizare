package presentation_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/presentation"
	"github.com/nadun96/quizplatform/internal/storage"
)

// D-202: the admin sees every presentation's size and deletes slides to free
// space; marks, notes and records stay.
func TestAdminDeletesPresentations(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.e.NewUser(auth.RoleAdmin)
	var p, busy presentation.Presentation
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/presentations", map[string]any{"title": "Inside a cell"}, 201, &p)
	p = f.upload(t, p.ID, 3)
	path := "/api/teacher/presentations/" + p.ID
	f.teacher.Call("POST", path+"/status", map[string]string{"status": "published"}, 200, nil)
	f.teacher.Call("PUT", path+"/notes/2", map[string]string{"text": "Ask about walls"}, 200, nil)
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/presentations", map[string]any{"title": "On now"}, 201, &busy)
	f.upload(t, busy.ID, 1)
	f.teacher.Call("POST", "/api/teacher/presentations/"+busy.ID+"/live", nil, 200, nil)

	one := func(sql string, args ...any) string {
		t.Helper()
		var id string
		if err := f.e.Pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	const pic = `decode(repeat('ab', 5000), 'hex')`
	cat := one(`INSERT INTO content.categories (classroom_id, name) VALUES ($1, 'Lions') RETURNING id::text`, f.class.ID)
	task := one(`INSERT INTO grading.pres_tasks (classroom_id, title, out_of) VALUES ($1, 'Talks', 20) RETURNING id::text`, f.class.ID)
	group := one(`INSERT INTO grading.pres_submissions (task_id, category_id, title, slides, ready, mark) VALUES ($1, $2, 'Volcanoes', 1, true, 17) RETURNING id::text`, task, cat)
	one(`INSERT INTO grading.pres_slides (submission_id, n, image) VALUES ($1, 1, `+pic+`) RETURNING n::text`, group)
	pl := one(`INSERT INTO poll.polls (teacher_id, classroom_id, title, join_code) VALUES ($1, $2, 'Show and tell', 'QQQQQQ') RETURNING id::text`, f.teacher.User.ID, f.class.ID)
	sub := one(`INSERT INTO poll.submissions (poll_id, owner_kind, owner_id, title, slides, ready, mark) VALUES ($1, 'class_group', $2, 'Rocks', 1, true, 5) RETURNING id::text`, pl, cat)
	one(`INSERT INTO poll.submission_slides (submission_id, n, image) VALUES ($1, 1, `+pic+`) RETURNING n::text`, sub)
	deck := one(`INSERT INTO deck.decks (kind, room_id, owner_id, title, slides, ready) VALUES ('meeting', gen_random_uuid(), $1, 'Rivers', 1, true) RETURNING id::text`, f.teacher.User.ID)
	one(`INSERT INTO deck.slides (deck_id, n, image) VALUES ($1, 1, `+pic+`) RETURNING n::text`, deck)

	type list struct {
		Presentations []storage.SlideSet
		Total         int
		Bytes         int64
	}
	const url = "/api/admin/storage/presentations"
	f.teacher.Call("GET", url, nil, 403, nil)
	f.teacher.Call("POST", url+"/delete", map[string]any{"ids": []string{p.ID}}, 403, nil)
	get := func(q string) list {
		t.Helper()
		var l list
		admin.Call("GET", url+q, nil, 200, &l)
		return l
	}
	l := get("")
	if l.Total != 5 || len(l.Presentations) != 5 || l.Bytes < 15000 {
		t.Fatalf("all: %+v", l)
	}
	for i := 1; i < len(l.Presentations); i++ {
		if l.Presentations[i-1].Bytes < l.Presentations[i].Bytes {
			t.Fatalf("largest first: %+v", l.Presentations)
		}
	}
	if l := get("?kind=lecture&q=cell"); l.Total != 1 || l.Presentations[0].Slides != 3 || l.Presentations[0].Course != "Grade 9" || l.Presentations[0].Bytes <= int64(len(pdf)) || l.Presentations[0].Live {
		t.Fatalf("lecture: %+v", l)
	}
	if l := get("?kind=group"); l.Total != 1 || l.Presentations[0].In != "Talks" || l.Presentations[0].Bytes != 5000 {
		t.Fatalf("group: %+v", l)
	}

	// Deleting: all but the one on the screen.
	var out struct {
		Items, Skipped int
		Bytes          int64
	}
	admin.Call("POST", url+"/delete", map[string]any{"ids": []string{}}, 400, nil)
	admin.Call("POST", url+"/delete", map[string]any{"ids": []string{p.ID, busy.ID, group, sub, deck}}, 200, &out)
	if out.Items != 4 || out.Skipped != 1 || out.Bytes < 15000 {
		t.Fatalf("deleted: %+v", out)
	}
	if l := get(""); l.Total != 1 || l.Presentations[0].ID != busy.ID || !l.Presentations[0].Live {
		t.Fatalf("left: %+v", l)
	}
	if got := one(`SELECT mark::float8::text || files_removed::text FROM grading.pres_submissions WHERE id = $1`, group); got != "17true" {
		t.Fatalf("group mark: %s", got)
	}
	if got := one(`SELECT mark::float8::text || slides::text || ready::text FROM poll.submissions WHERE id = $1`, sub); got != "50false" {
		t.Fatalf("poll mark: %s", got)
	}

	// One left live since yesterday was only forgotten.
	if _, err := f.e.Pool.Exec(ctx, `UPDATE presentation.lives SET started_at = now() - interval '1 day'`); err != nil {
		t.Fatal(err)
	}
	admin.Call("POST", url+"/delete", map[string]any{"ids": []string{busy.ID}}, 200, &out)
	if out.Items != 1 || out.Skipped != 0 || get("").Total != 0 {
		t.Fatalf("forgotten live: %+v", out)
	}

	// The teacher's presentation is a draft without slides; its notes wait for
	// a new file, which gets a new version.
	var after presentation.Presentation
	f.teacher.Call("GET", path, nil, 200, &after)
	if after.Slides != 0 || after.Status != "draft" || after.Version != p.Version || after.FileBytes != 0 {
		t.Fatalf("after: %+v", after)
	}
	if c := status(t, f.teacher, "POST", path+"/status", "application/json", []byte(`{"status":"published"}`), 409); c != "presentation_empty" {
		t.Fatal(c)
	}
	if again := f.upload(t, p.ID, 3); again.Version <= p.Version || again.Slides != 3 {
		t.Fatalf("uploaded again: %+v", again)
	}
	if _, raw := f.teacher.Do("GET", path+"/notes", nil); !strings.Contains(string(raw), "Ask about walls") {
		t.Fatalf("notes: %s", raw)
	}
	if n := one(`SELECT count(*)::text FROM audit.events WHERE action = 'slides_deleted'`); n != "5" {
		t.Fatal(fmt.Sprintf("audited %s", n))
	}
}
