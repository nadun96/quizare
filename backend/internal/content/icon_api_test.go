package content_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"testing"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
)

func pngOf(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 200, 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func iconGet(c *apptest.Client, classID, query string) (int, []byte) {
	return c.Raw("GET", "/api/classrooms/"+classID+"/icon"+query, "", nil)
}

// D-167: a classroom's icon, set by its owner, at most 256 KB, kept as a
// 128×128 JPEG, seen by its teachers and students only.
func TestClassroomIcon(t *testing.T) {
	e := apptest.New(t)
	owner := e.NewUser(auth.RoleTeacher)
	stranger := e.NewUser(auth.RoleTeacher)
	student := e.NewUser(auth.RoleStudent)
	c := newClassroom(t, owner, map[string]any{"name": "Art 9"})
	url := "/api/teacher/classrooms/" + c.ID + "/icon"
	if c.Icon != "" {
		t.Fatalf("new classroom has icon %q", c.Icon)
	}

	if code, _ := owner.Raw("PUT", url, "image/png", []byte("not a picture")); code != 422 {
		t.Fatalf("garbage: %d", code)
	}
	if code, _ := owner.Raw("PUT", url, "image/png", make([]byte, 256<<10+1)); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("too big: %d", code)
	}
	if code, _ := stranger.Raw("PUT", url, "image/png", pngOf(300, 200)); code != 404 {
		t.Fatalf("stranger: %d", code)
	}
	code, body := owner.Raw("PUT", url, "image/png", pngOf(300, 200))
	if code != 200 {
		t.Fatalf("upload: %d %s", code, body)
	}
	var got content.Classroom
	owner.Call("GET", "/api/teacher/classrooms/"+c.ID, nil, 200, &got)
	if len(got.Icon) != 12 {
		t.Fatalf("icon version = %q", got.Icon)
	}

	// A 128×128 JPEG, cached by version.
	code, img := iconGet(owner, c.ID, "?v="+got.Icon)
	if code != 200 {
		t.Fatalf("get: %d", code)
	}
	if cfg, err := jpeg.DecodeConfig(bytes.NewReader(img)); err != nil || cfg.Width != 128 || cfg.Height != 128 {
		t.Fatalf("stored %v %+v", err, cfg)
	}
	if code, _ := iconGet(stranger, c.ID, ""); code != 404 {
		t.Fatalf("stranger sees it: %d", code)
	}
	if code, _ := iconGet(student, c.ID, ""); code != 404 {
		t.Fatalf("not enrolled sees it: %d", code)
	}
	student.Call("POST", "/api/enrolments", map[string]string{"join_code": c.JoinCode}, 200, nil)
	if code, _ := iconGet(student, c.ID, ""); code != 200 {
		t.Fatalf("enrolled can't see it: %d", code)
	}
	var mine struct{ Classrooms []content.StudentClassroom }
	student.Call("GET", "/api/my/classrooms", nil, 200, &mine)
	if len(mine.Classrooms) != 1 || mine.Classrooms[0].Icon != got.Icon {
		t.Fatalf("my classrooms = %+v", mine.Classrooms)
	}

	owner.Call("DELETE", url, nil, 204, nil)
	if code, _ := iconGet(owner, c.ID, ""); code != 404 {
		t.Fatalf("after delete: %d", code)
	}
	owner.Call("GET", "/api/teacher/classrooms/"+c.ID, nil, 200, &got)
	if got.Icon != "" {
		t.Fatalf("icon still %q", got.Icon)
	}
}
