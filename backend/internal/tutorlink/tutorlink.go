// Package tutorlink connects the platform to the separate tutoring service
// (ADR-18, ADR-23, D-59). The platform signs short-lived tokens naming the
// logged-in person, so tutoring needs no second login (TS-NFR-52), and
// answers the tutoring service's questions about classrooms through an
// internal API, so tutoring never reads the platform's tables (TS-NFR-51).
//
// Both directions use HS256 tokens with one shared secret file (like the
// master key, never an environment variable). Tokens for people last 5
// minutes: the browser asks for a new one as it goes, so logging out of the
// platform ends tutoring access within minutes.
package tutorlink

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/content"
	"github.com/nadun96/quizplatform/internal/mail"
	"github.com/nadun96/quizplatform/internal/oversight"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

const (
	// Issuer and audiences: a person's token is for tutoring; the tutoring
	// service's own calls are for the platform. Neither is accepted the other way.
	Issuer           = "quiz-platform"
	AudienceTutoring = "tutoring"
	ServiceIssuer    = "tutoring"
	AudiencePlatform = "quiz-platform"

	UserTokenTTL = 5 * time.Minute
	// Service tokens are minted per call; a minute covers clock drift.
	maxServiceTTL = 2 * time.Minute
)

// UserClaims is what tutoring learns about the person.
type UserClaims struct {
	jwt.RegisteredClaims
	Name   string `json:"name"`
	Role   string `json:"role"`
	Avatar string `json:"avatar,omitempty"`
}

// Classrooms answers whether someone teaches or studies in a classroom.
type Classrooms interface {
	ClassroomAccess(ctx context.Context, classroomID, userID string) (content.Classroom, string, error)
	CategoryMembers(ctx context.Context, teacherID, classroomID string) ([]content.CategoryMember, error)
	// For scheduling (D-84): someone's classrooms, and a classroom's people.
	TutoringClassrooms(ctx context.Context, userID string) ([]content.TutoringClassroom, error)
	ClassroomMembers(ctx context.Context, classroomID string) (string, []string, error)
	// For a session under a topic (D-147).
	TopicContext(ctx context.Context, teacherID, topicID string) (content.TopicContext, error)
}

// Teachers finds teacher accounts, for co-teachers (TS-FR-70), and anyone's
// name and email, for reminders (D-84).
type Teachers interface {
	ActiveTeacher(ctx context.Context, email string) (auth.User, error)
	UsersByID(ctx context.Context, ids []string) (map[string]auth.User, error)
}

// Mailer queues emails (the platform's email jobs).
type Mailer func(ctx context.Context, msgs []mail.Message) error

type Service struct {
	secret     []byte
	url        string // the tutoring service's public address
	classrooms Classrooms
	teachers   Teachers
	mail       Mailer
	now        func() time.Time
	pauses     Pauses
	look       func(ctx context.Context, teacherID string) string
}

// SetLookDefault tells tutoring how a teacher's new sessions look (D-169).
func (s *Service) SetLookDefault(f func(ctx context.Context, teacherID string) string) {
	if s != nil {
		s.look = f
	}
}

// Pauses says why new activities are paused for a teacher (D-90).
type Pauses func(ctx context.Context, teacherID string) (reason string, paused bool, err error)

// SetPauses lets tutoring refuse new sessions while the admin has paused
// new activities; a nil service (tutoring off) ignores it.
func (s *Service) SetPauses(p Pauses) {
	if s != nil {
		s.pauses = p
	}
}

// New returns nil when tutoring isn't configured: the platform then shows no
// tutoring features (TS-NFR-55).
func New(secret []byte, url string, classrooms Classrooms, teachers Teachers, send Mailer) *Service {
	if len(secret) == 0 || url == "" {
		return nil
	}
	return &Service{secret: secret, url: strings.TrimRight(url, "/"), classrooms: classrooms, teachers: teachers, mail: send, now: time.Now}
}

func jti() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// UserToken signs a token for u, valid for UserTokenTTL.
func (s *Service) UserToken(u auth.User) (string, time.Time, error) {
	now := s.now()
	exp := now.Add(UserTokenTTL)
	role := string(u.Role)
	c := UserClaims{
		RegisteredClaims: jwt.RegisteredClaims{Issuer: Issuer, Subject: u.ID, Audience: jwt.ClaimStrings{AudienceTutoring},
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(exp), ID: jti()},
		Name: u.Name, Role: role, Avatar: u.Avatar,
	}
	t, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.secret)
	return t, exp, err
}

// verifyService checks a token the tutoring service sent with its call.
func (s *Service) verifyService(raw string) error {
	var c jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(ServiceIssuer), jwt.WithAudience(AudiencePlatform),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(s.now), jwt.WithLeeway(30*time.Second))
	if err != nil {
		return err
	}
	if c.ExpiresAt.Sub(c.IssuedAt.Time) > maxServiceTTL {
		return errors.New("service token lives too long")
	}
	return nil
}

// ---------- HTTP ----------

// UserRoutes mounts /api/tutoring for logged-in people.
func UserRoutes(s *Service) func(chi.Router) {
	return func(r chi.Router) {
		r.Method("GET", "/config", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			if s == nil {
				httpx.JSON(w, 200, map[string]any{"enabled": false})
				return nil
			}
			httpx.JSON(w, 200, map[string]any{"enabled": true, "url": s.url})
			return nil
		}))
		r.Method("POST", "/token", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			if s == nil {
				return httpx.ErrNotFound
			}
			u, ok := auth.CurrentUser(r.Context())
			if !ok {
				return httpx.ErrUnauthorized
			}
			t, exp, err := s.UserToken(u)
			if err != nil {
				return err
			}
			w.Header().Set("Cache-Control", "no-store")
			httpx.JSON(w, 200, map[string]any{"token": t, "expires_at": exp, "url": s.url})
			return nil
		}))
	}
}

// InternalRoutes mounts /internal/tutoring, outside /api: Caddy forwards
// only /api, /ws, /beacon and /healthz, so this is reachable only from the
// server's own network, and every call must carry a service token too.
func InternalRoutes(s *Service) func(chi.Router) {
	return func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
				if s == nil || !ok || s.verifyService(raw) != nil {
					httpx.WriteError(w, r, httpx.ErrNotFound)
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		r.Method("POST", "/access", httpx.Handler(s.handleAccess))
		r.Method("POST", "/teacher", httpx.Handler(s.handleTeacher))
		r.Method("POST", "/categories", httpx.Handler(s.handleCategories))
		r.Method("POST", "/topic", httpx.Handler(s.handleTopic))
		r.Method("POST", "/classrooms", httpx.Handler(s.handleClassrooms))
		r.Method("POST", "/notify", httpx.Handler(s.handleNotify))
	}
}

// handleClassrooms lists the classrooms someone teaches or is actively
// enrolled in, for their calendar of sessions (D-84, TS-FR-86).
func (s *Service) handleClassrooms(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		UserID string `json:"user_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	list, err := s.classrooms.TutoringClassrooms(r.Context(), in.UserID)
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]any{"classrooms": list})
	return nil
}

// NotifyInput is an email from tutoring: a reminder, a change or a
// cancellation (D-84, TS-FR-87). It goes to the classroom's teacher and,
// with Students, its active students, and to the people named (co-teachers),
// each once, to active accounts only.
type NotifyInput struct {
	ClassroomID string   `json:"classroom_id"`
	Students    bool     `json:"students"`
	UserIDs     []string `json:"user_ids"`
	Subject     string   `json:"subject"`
	Body        string   `json:"body"`
}

func (s *Service) handleNotify(w http.ResponseWriter, r *http.Request) error {
	var in NotifyInput
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Subject) == "" || len(in.Subject) > 200 || len(in.Body) > 4000 {
		return httpx.Invalid(map[string]string{"subject": "a subject of up to 200 characters, and a body of up to 4,000"})
	}
	teacher, students, err := s.classrooms.ClassroomMembers(r.Context(), in.ClassroomID)
	if err != nil {
		return err
	}
	ids := append([]string{teacher}, in.UserIDs...)
	if in.Students {
		ids = append(ids, students...)
	}
	users, err := s.teachers.UsersByID(r.Context(), ids)
	if err != nil {
		return err
	}
	var msgs []mail.Message
	for _, u := range users {
		if u.Status == "active" && u.Email != "" {
			msgs = append(msgs, mail.Message{To: u.Email, Subject: in.Subject, Body: in.Body})
		}
	}
	if len(msgs) > 0 && s.mail != nil {
		if err := s.mail(r.Context(), msgs); err != nil {
			return err
		}
	}
	httpx.JSON(w, 200, map[string]int{"sent": len(msgs)})
	return nil
}

// AccessResult tells tutoring how a person may take part in a classroom's
// sessions; Role is "teacher" or "student".
type AccessResult struct {
	ClassroomID   string `json:"classroom_id"`
	ClassroomName string `json:"classroom_name"`
	TeacherID     string `json:"teacher_id"`
	Archived      bool   `json:"archived"`
	Role          string `json:"role"`
	// Paused, for a teacher, is why they may not start sessions now (D-90).
	Paused string `json:"paused,omitempty"`
	// Look, for a teacher, is how their new sessions look (D-169).
	Look string `json:"look,omitempty"`
}

// handleTeacher finds an active teacher by email: their id and name only.
func (s *Service) handleTeacher(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Email string `json:"email"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	u, err := s.teachers.ActiveTeacher(r.Context(), in.Email)
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]string{"id": u.ID, "name": u.Name})
	return nil
}

// CategoryGroup is a classroom category and its active students, for
// forming breakout groups from categories (TS-FR-50, D-79).
type CategoryGroup struct {
	Name    string   `json:"name"`
	Color   int      `json:"color"`
	UserIDs []string `json:"user_ids"`
}

// handleCategories lists a classroom's categories with their students, as
// its teacher would see them.
// handleTopic says which classroom a topic is in.
func (s *Service) handleTopic(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		TopicID string `json:"topic_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	tc, err := s.classrooms.TopicContext(r.Context(), "", in.TopicID)
	if err != nil {
		return err
	}
	httpx.JSON(w, 200, map[string]string{"classroom_id": tc.ClassroomID})
	return nil
}

func (s *Service) handleCategories(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		ClassroomID string `json:"classroom_id"`
		TeacherID   string `json:"teacher_id"`
		SetID       string `json:"set_id"` // the purpose whose groups to use (D-192); "": the general ones
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	members, err := s.classrooms.CategoryMembers(r.Context(), in.TeacherID, in.ClassroomID)
	if err != nil {
		return err
	}
	out := []CategoryGroup{}
	idx := map[string]int{}
	for _, m := range members {
		if (m.SetID == nil && in.SetID != "") || (m.SetID != nil && *m.SetID != in.SetID) {
			continue // another purpose's
		}
		i, ok := idx[m.CategoryID]
		if !ok {
			i = len(out)
			idx[m.CategoryID] = i
			out = append(out, CategoryGroup{Name: m.CategoryName, Color: m.Color, UserIDs: []string{}})
		}
		out[i].UserIDs = append(out[i].UserIDs, m.UserID)
	}
	httpx.JSON(w, 200, map[string]any{"categories": out})
	return nil
}

func (s *Service) handleAccess(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		ClassroomID string `json:"classroom_id"`
		UserID      string `json:"user_id"`
	}
	if err := httpx.Decode(w, r, &in); err != nil {
		return err
	}
	c, role, err := s.classrooms.ClassroomAccess(r.Context(), in.ClassroomID, in.UserID)
	if err != nil {
		return err // "not enrolled", "pending" and the like keep their codes for tutoring to show
	}
	res := AccessResult{ClassroomID: c.ID, ClassroomName: c.Name, TeacherID: c.TeacherID, Archived: c.Archived, Role: role}
	if role != "student" && s.pauses != nil {
		reason, paused, err := s.pauses(r.Context(), in.UserID)
		if err != nil {
			return err
		}
		if paused {
			res.Paused = oversight.PausedMessage(reason)
		}
	}
	if role != "student" && s.look != nil {
		res.Look = s.look(r.Context(), in.UserID)
	}
	httpx.JSON(w, 200, res)
	return nil
}
