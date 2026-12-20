// Package platform calls the quiz platform's internal API (TS-NFR-51,
// D-59): tutoring never reads the platform's tables.
package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/nadun96/quizplatform/tutoring/internal/authn"
	"github.com/nadun96/quizplatform/tutoring/internal/web"
)

// Access is how a person may take part in a classroom: Role is "teacher"
// or "student".
type Access struct {
	ClassroomID   string `json:"classroom_id"`
	ClassroomName string `json:"classroom_name"`
	TeacherID     string `json:"teacher_id"`
	Archived      bool   `json:"archived"`
	Role          string `json:"role"`
	// Paused, for a teacher, is why the admin has paused new activities (D-90).
	Paused string `json:"paused,omitempty"`
	// Look, for a teacher, is how their new sessions look (D-169).
	Look string `json:"look,omitempty"`
}

type Client struct {
	base string // the platform's address on the server's network
	keys authn.Keys
	http *http.Client
}

func New(base string, keys authn.Keys) *Client {
	return &Client{base: strings.TrimRight(base, "/"), keys: keys, http: &http.Client{Timeout: 5 * time.Second}}
}

// ErrUnavailable: the platform didn't answer; the person should retry.
var ErrUnavailable = web.NewError(http.StatusServiceUnavailable, "platform_unavailable", "the quiz platform isn't answering; try again in a moment")

// Access asks the platform whether userID teaches or studies in the
// classroom. Joining may enrol a student, as joining a quiz does (BR-02).
// The platform's refusals ("not enrolled", "pending") come back as errors
// with its codes and messages, for the page to show.
func (c *Client) Access(ctx context.Context, classroomID, userID string) (Access, error) {
	var a Access
	token, err := c.keys.ServiceToken()
	if err != nil {
		return a, err
	}
	body, _ := json.Marshal(map[string]string{"classroom_id": classroomID, "user_id": userID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/tutoring/access", bytes.NewReader(body))
	if err != nil {
		return a, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return a, ErrUnavailable
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
		return a, json.NewDecoder(resp.Body).Decode(&a)
	case resp.StatusCode >= 500:
		return a, ErrUnavailable
	}
	e := &web.Error{Status: resp.StatusCode}
	if json.NewDecoder(resp.Body).Decode(e) != nil || e.Code == "" {
		return a, fmt.Errorf("platform access: status %d", resp.StatusCode)
	}
	if e.Status == http.StatusUnprocessableEntity { // the classroom needs a student ID first
		return a, web.NewError(http.StatusForbidden, "student_number_required", "this classroom needs your student ID: join it from your classes page first")
	}
	return a, e
}

// Person is a teacher the platform found.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Teacher finds an active teacher account by email, for co-teachers
// (TS-FR-70). Anyone else is "not found".
func (c *Client) Teacher(ctx context.Context, email string) (Person, error) {
	var p Person
	token, err := c.keys.ServiceToken()
	if err != nil {
		return p, err
	}
	body, _ := json.Marshal(map[string]string{"email": email})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/tutoring/teacher", bytes.NewReader(body))
	if err != nil {
		return p, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return p, ErrUnavailable
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
		return p, json.NewDecoder(resp.Body).Decode(&p)
	case resp.StatusCode == http.StatusNotFound:
		return p, web.ErrNotFound
	}
	return p, ErrUnavailable
}

// Category is a classroom category and its active students (D-79).
type Category struct {
	Name    string   `json:"name"`
	Color   int      `json:"color"`
	UserIDs []string `json:"user_ids"`
}

// Categories lists a classroom's categories with their students, for
// forming breakout groups (TS-FR-50); teacherID must teach the classroom.
// setID is the purpose whose groups to use (D-192); "" is the general ones.
func (c *Client) Categories(ctx context.Context, classroomID, teacherID, setID string) ([]Category, error) {
	token, err := c.keys.ServiceToken()
	if err != nil {
		return nil, err
	}
	ask := map[string]string{"classroom_id": classroomID, "teacher_id": teacherID}
	if setID != "" { // a platform from before D-192 refuses the field
		ask["set_id"] = setID
	}
	body, _ := json.Marshal(ask)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/tutoring/categories", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, ErrUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		var out struct {
			Categories []Category `json:"categories"`
		}
		return out.Categories, json.NewDecoder(resp.Body).Decode(&out)
	case http.StatusNotFound:
		return nil, web.ErrNotFound
	}
	return nil, ErrUnavailable
}

// post sends one internal request and decodes a 200 answer into out.
func (c *Client) post(ctx context.Context, path string, in, out any) error {
	token, err := c.keys.ServiceToken()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/tutoring/"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		if out == nil {
			return nil
		}
		return json.NewDecoder(resp.Body).Decode(out)
	case http.StatusNotFound:
		return web.ErrNotFound
	}
	return ErrUnavailable
}

// Classroom is one someone teaches or is actively enrolled in (D-84).
type Classroom struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"` // teacher or student
}

// Classrooms lists someone's classrooms, for their calendar (TS-FR-86).
func (c *Client) Classrooms(ctx context.Context, userID string) ([]Classroom, error) {
	var out struct {
		Classrooms []Classroom `json:"classrooms"`
	}
	err := c.post(ctx, "classrooms", map[string]string{"user_id": userID}, &out)
	return out.Classrooms, err
}

// TopicClassroom says which classroom a topic is in (D-147).
func (c *Client) TopicClassroom(ctx context.Context, topicID string) (string, error) {
	var out struct {
		ClassroomID string `json:"classroom_id"`
	}
	err := c.post(ctx, "topic", map[string]string{"topic_id": topicID}, &out)
	return out.ClassroomID, err
}

// Notice is an email to a classroom's people: its teacher, its active
// students when Students is set, and the people named (D-84, TS-FR-87).
type Notice struct {
	ClassroomID string   `json:"classroom_id"`
	Students    bool     `json:"students"`
	UserIDs     []string `json:"user_ids"`
	Subject     string   `json:"subject"`
	Body        string   `json:"body"`
}

// Notify has the platform email a notice.
func (c *Client) Notify(ctx context.Context, n Notice) error {
	if n.UserIDs == nil {
		n.UserIDs = []string{}
	}
	return c.post(ctx, "notify", n, nil)
}
