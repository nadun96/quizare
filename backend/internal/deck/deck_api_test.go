package deck_test

import (
	"bytes"
	"context"
	"mime/multipart"
	"strconv"
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/deck"
	"github.com/nadun96/quizplatform/internal/meet"
	"github.com/nadun96/quizplatform/internal/platform/dbtest"
)

func TestMain(m *testing.M) { dbtest.Main(m) }

var jpeg = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0, 1, 1, 0, 0, 1, 0, 1, 0, 0, 0xFF, 0xD9}

func putSlide(t *testing.T, c *apptest.Client, id string, n, want int) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("image", "s.jpg")
	fw.Write(jpeg)
	w.WriteField("text", "words")
	w.Close()
	if code, body := c.Raw("PUT", "/api/decks/"+id+"/slides/"+strconv.Itoa(n), w.FormDataContentType(), buf.Bytes()); code != want {
		t.Fatalf("slide %d: %d %s", n, code, body)
	}
}

func upload(t *testing.T, c *apptest.Client, room string, title string, slides int) deck.Deck {
	t.Helper()
	var d deck.Deck
	c.Call("POST", room+"/decks", map[string]any{"title": title, "file_name": title + ".pdf", "slides": slides}, 201, &d)
	for n := 1; n <= slides; n++ {
		putSlide(t, c, d.ID, n, 204)
	}
	c.Call("POST", "/api/decks/"+d.ID+"/finish", nil, 200, &d)
	return d
}

type screenOut struct{ Screen *deck.Screen }

// D-170: slides in a meeting. The host shows an upload or one of their
// presentations; students upload theirs once allowed and present when the
// host hands them the controls; everyone follows; the host takes over and stops.
func TestMeetingSlides(t *testing.T) {
	e := apptest.New(t)
	ctx := context.Background()
	host := e.NewUser(auth.RoleTeacher)
	var c content.Classroom
	host.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "Geography"}, 201, &c)
	amaya, ben, outsider := e.NewUser(auth.RoleStudent), e.NewUser(auth.RoleStudent), e.NewUser(auth.RoleStudent)
	for _, s := range []*apptest.Client{amaya, ben} {
		s.Call("POST", "/api/enrolments", map[string]string{"join_code": c.JoinCode}, 200, nil)
	}
	if _, err := e.Pool.Exec(ctx, `UPDATE content.enrolments SET status = 'active' WHERE classroom_id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	var m meet.Meeting
	host.Call("POST", "/api/teacher/meetings", map[string]any{"title": "Rivers", "classroom_id": c.ID}, 201, &m)
	room := "/api/rooms/meetings/" + m.ID

	var v deck.RoomView
	host.Call("GET", room+"/slides", nil, 200, &v)
	if !v.CanControl || !v.CanUpload || v.Screen != nil {
		t.Fatalf("host view = %+v", v)
	}
	amaya.Call("GET", room+"/slides", nil, 200, &v)
	if v.CanControl || v.CanUpload {
		t.Fatalf("student view = %+v", v)
	}
	outsider.Call("GET", room+"/slides", nil, 404, nil)
	host.Call("GET", "/api/rooms/nothing/"+m.ID+"/slides", nil, 404, nil)

	// The host's own upload; students can't upload yet.
	mine := upload(t, host, room, "Deltas", 2)
	amaya.Call("POST", room+"/decks", map[string]any{"title": "Mine", "slides": 1}, 403, nil)
	amaya.Call("PUT", room+"/slides", map[string]any{"student_decks": true}, 403, nil)
	host.Call("PUT", room+"/slides", map[string]any{"student_decks": true}, 200, &v)
	if !v.StudentDecks {
		t.Fatalf("settings = %+v", v)
	}
	theirs := upload(t, amaya, room, "Floods", 3)
	amaya.Call("GET", room+"/slides", nil, 200, &v)
	if len(v.Decks) != 1 || v.Decks[0].ID != theirs.ID || !v.Decks[0].Mine {
		t.Fatalf("Amaya's decks = %+v", v.Decks)
	}
	host.Call("GET", room+"/slides", nil, 200, &v)
	if len(v.Decks) != 2 {
		t.Fatalf("host sees %d decks", len(v.Decks))
	}
	ben.Call("GET", "/api/decks/"+theirs.ID+"/slides/1", nil, 404, nil) // not on the screen

	// The host shows their slides; only the host turns them.
	var out screenOut
	amaya.Call("PUT", room+"/screen", map[string]any{"deck_id": mine.ID}, 403, nil)
	host.Call("PUT", room+"/screen", map[string]any{"deck_id": mine.ID}, 200, &out)
	if out.Screen == nil || out.Screen.Slide != 1 || out.Screen.PresenterName != "" {
		t.Fatalf("shown = %+v", out.Screen)
	}
	ben.Call("PUT", room+"/screen/slide", map[string]int{"n": 2}, 403, nil)
	host.Call("PUT", room+"/screen/slide", map[string]int{"n": 3}, 422, nil)
	host.Call("PUT", room+"/screen/slide", map[string]int{"n": 2}, 200, nil)
	ben.Call("GET", room+"/screen", nil, 200, &out)
	if out.Screen.Slide != 2 || out.Screen.Title != "Deltas" {
		t.Fatalf("Ben follows %+v", out.Screen)
	}
	ben.Call("GET", "/api/decks/"+mine.ID+"/slides/2", nil, 200, nil)

	// Handing Amaya the controls of her own slides.
	host.Call("PUT", room+"/screen", map[string]any{"deck_id": theirs.ID, "presenter": "owner"}, 200, &out)
	amaya.Call("GET", room+"/screen", nil, 200, &out)
	if !out.Screen.Presenting || !out.Screen.Mine || out.Screen.Slide != 1 {
		t.Fatalf("Amaya presenting = %+v", out.Screen)
	}
	ben.Call("GET", room+"/screen", nil, 200, &out)
	if out.Screen.Presenting || out.Screen.PresenterName != amaya.User.Name {
		t.Fatalf("Ben sees %+v", out.Screen)
	}
	amaya.Call("PUT", room+"/screen/slide", map[string]int{"n": 3}, 200, nil)
	ben.Call("PUT", room+"/screen/slide", map[string]int{"n": 2}, 403, nil)
	amaya.Call("DELETE", "/api/decks/"+theirs.ID, nil, 409, nil) // on the screen
	// The host takes over on the same slide.
	out = screenOut{}
	host.Call("PUT", room+"/screen", map[string]any{"deck_id": theirs.ID}, 200, &out)
	if out.Screen.Slide != 3 || out.Screen.PresenterName != "" {
		t.Fatalf("taken over: %+v", out.Screen)
	}
	amaya.Call("PUT", room+"/screen/slide", map[string]int{"n": 1}, 403, nil)
	amaya.Call("DELETE", room+"/screen", nil, 403, nil)
	host.Call("DELETE", room+"/screen", nil, 204, nil)
	out = screenOut{}
	ben.Call("GET", room+"/screen", nil, 200, &out)
	if out.Screen != nil {
		t.Fatalf("still on: %+v", out.Screen)
	}

	// One of the host's presentations, copied in.
	var pid string
	if err := e.Pool.QueryRow(ctx, `WITH m AS (INSERT INTO content.modules (classroom_id, name) VALUES ($1, 'M') RETURNING id),
			tp AS (INSERT INTO content.topics (module_id, name) SELECT id, 'T' FROM m RETURNING id)
		INSERT INTO presentation.presentations (topic_id, teacher_id, title, version) SELECT id, $2, 'Lesson slides', 1 FROM tp RETURNING id::text`, c.ID, host.User.ID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Pool.Exec(ctx, `INSERT INTO presentation.files (presentation_id, version, name, slides) VALUES ($1, 1, 'lesson.pdf', 2)`, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Pool.Exec(ctx, `INSERT INTO presentation.slides (presentation_id, version, n, image, width, height) VALUES ($1, 1, 1, $2, 10, 10), ($1, 1, 2, $2, 10, 10)`, pid, jpeg); err != nil {
		t.Fatal(err)
	}
	var list struct{ Presentations []deck.Presentation }
	host.Call("GET", room+"/presentations", nil, 200, &list)
	if len(list.Presentations) != 1 || list.Presentations[0].Slides != 2 {
		t.Fatalf("presentations = %+v", list.Presentations)
	}
	amaya.Call("GET", room+"/presentations", nil, 403, nil)
	var copied deck.Deck
	host.Call("POST", room+"/decks/from-presentation", map[string]string{"presentation_id": pid}, 201, &copied)
	if !copied.Ready || copied.Slides != 2 || copied.Title != "Lesson slides" {
		t.Fatalf("copied = %+v", copied)
	}
	host.Call("PUT", room+"/screen", map[string]any{"deck_id": copied.ID}, 200, nil)
	amaya.Call("GET", "/api/decks/"+copied.ID+"/slides/2", nil, 200, nil)

	// Students delete their own; the meeting going takes the rest.
	host.Call("DELETE", room+"/screen", nil, 204, nil)
	ben.Call("DELETE", "/api/decks/"+theirs.ID, nil, 404, nil)
	amaya.Call("DELETE", "/api/decks/"+theirs.ID, nil, 204, nil)
	if _, err := e.Pool.Exec(ctx, `DELETE FROM meet.meetings WHERE id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := e.Pool.QueryRow(ctx, `SELECT count(*) FROM deck.decks`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("decks left: %d %v", left, err)
	}
}

// A tutoring session's room is registered by its classroom's teacher; the
// classroom says who takes part.
func TestTutoringSlides(t *testing.T) {
	e := apptest.New(t)
	ctx := context.Background()
	teacher, stranger := e.NewUser(auth.RoleTeacher), e.NewUser(auth.RoleTeacher)
	var c content.Classroom
	teacher.Call("POST", "/api/teacher/classrooms", map[string]any{"name": "Maths"}, 201, &c)
	student := e.NewUser(auth.RoleStudent)
	student.Call("POST", "/api/enrolments", map[string]string{"join_code": c.JoinCode}, 200, nil)
	if _, err := e.Pool.Exec(ctx, `UPDATE content.enrolments SET status = 'active' WHERE classroom_id = $1`, c.ID); err != nil {
		t.Fatal(err)
	}
	session := "5f0c7a3e-2b1d-4c8e-9a6f-0123456789ab"
	room := "/api/rooms/tutoring/" + session

	teacher.Call("GET", room+"/slides", nil, 404, nil) // not registered yet
	stranger.Call("PUT", room+"/slides", map[string]any{"classroom_id": c.ID}, 404, nil)
	var v deck.RoomView
	teacher.Call("PUT", room+"/slides", map[string]any{"classroom_id": c.ID}, 200, &v)
	if !v.CanControl {
		t.Fatalf("teacher = %+v", v)
	}
	student.Call("GET", room+"/slides", nil, 200, &v)
	if v.CanControl {
		t.Fatalf("student = %+v", v)
	}
	stranger.Call("GET", room+"/slides", nil, 404, nil)
	d := upload(t, teacher, room, "Fractions", 1)
	teacher.Call("PUT", room+"/screen", map[string]any{"deck_id": d.ID}, 200, nil)
	var out screenOut
	student.Call("GET", room+"/screen", nil, 200, &out)
	if out.Screen == nil || out.Screen.Title != "Fractions" {
		t.Fatalf("student follows %+v", out.Screen)
	}
	// PowerPoint needs Drive.
	if code, _ := teacher.Raw("POST", room+"/decks/convert", "application/octet-stream", []byte("PK")); code == 200 {
		t.Fatalf("converted without Drive")
	}
}
