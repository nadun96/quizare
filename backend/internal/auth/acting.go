package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// An admin opens the platform as a teacher (D-186): they see and run that
// teacher's pages with the teacher's rights and nothing more. The admin's
// session carries it, so it ends with the session, on "Stop", or after
// actingFor. What they do is logged in the admin's name, and the teacher's
// private mail, account and connected accounts stay closed.

const actingFor = 2 * time.Hour

// Acting is the admin behind a teacher's view.
type Acting struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Until time.Time `json:"until"`
}

// The teacher columns of a session that stands for one, beside sessions (s).
const (
	actingJoin   = `LEFT JOIN auth.users t ON t.id = s.acting_as AND t.status = 'active' AND t.role = 'teacher'`
	actingSelect = `s.acting_until, coalesce(t.id::text, ''), coalesce(t.email, ''), coalesce(t.name, ''), t.email_verified_at IS NOT NULL, coalesce(t.avatar_version, 'e:' || t.figure, ''), coalesce(t.auth_source = 'directory', false)`
)

// seen returns whom the session shows the platform to: the teacher while an
// admin acts as one, otherwise its own user.
func (c cachedSession) seen(now time.Time) User {
	if c.user.Role != RoleAdmin || c.acting.ID == "" || c.actingUntil == nil || !now.Before(*c.actingUntil) {
		return c.user
	}
	u := c.acting
	u.Role, u.Status = RoleTeacher, StatusActive
	u.Acting = &Acting{ID: c.user.ID, Name: c.user.Name, Until: *c.actingUntil}
	return u
}

var (
	errActingTarget = httpx.BadRequest("only an active teacher's account can be opened")
	errActingClosed = httpx.NewError(http.StatusForbidden, "acting", "this stays private to the teacher; stop viewing as them first")
)

// StartActing makes the admin's session stand for a teacher.
func (s *Service) StartActing(ctx context.Context, admin User, token, teacherID string) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var role Role
		var status string
		var synthetic bool
		err := tx.QueryRow(ctx, `SELECT role, status, synthetic FROM auth.users WHERE id=$1 AND status <> 'deleted'`, teacherID).Scan(&role, &status, &synthetic)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		if role != RoleTeacher || status != StatusActive || synthetic {
			return errActingTarget
		}
		if _, err := tx.Exec(ctx, `UPDATE auth.sessions SET acting_as=$2, acting_until=$3 WHERE token_hash=$1 AND user_id=$4`,
			hashToken(token), teacherID, s.now().Add(actingFor), admin.ID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, admin.ID, "acting_started", "user", teacherID, nil)
	})
	s.dropCache(string(hashToken(token)))
	return err
}

// StopActing gives the session back to the admin; nothing happens when it
// already is theirs.
func (s *Service) StopActing(ctx context.Context, token string) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var admin, teacher string
		err := tx.QueryRow(ctx, `SELECT user_id, acting_as FROM auth.sessions WHERE token_hash=$1 AND acting_as IS NOT NULL FOR UPDATE`, hashToken(token)).Scan(&admin, &teacher)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE auth.sessions SET acting_as=NULL, acting_until=NULL WHERE token_hash=$1`, hashToken(token)); err != nil {
			return err
		}
		return audit.Log(audit.WithActorRole(context.WithoutCancel(ctx), "admin"), tx, admin, "acting_stopped", "user", teacher, nil)
	})
	s.dropCache(string(hashToken(token)))
	return err
}

// actingClosed says whether a request stays closed to an admin acting as a
// teacher: the teacher's account, their mail, and the accounts they
// connected (AI keys, Google Drive, sign-in providers).
func actingClosed(method, path string) bool {
	write := method != http.MethodGet && method != http.MethodHead
	under := func(p string) bool { return path == p || strings.HasPrefix(path, p+"/") }
	switch {
	case path == "/api/auth/me":
		return write
	case under("/api/auth/me"), under("/api/auth/oidc"),
		under("/api/my/inbox"), under("/api/my/announcements"), under("/api/my/contacts"), under("/api/my/conversations"),
		path == "/api/teacher/drive/connect":
		return true
	case under("/api/teacher/llm-keys"), under("/api/teacher/drive"):
		return write
	}
	return false
}

// actAs checks and records a request made while acting; the returned context
// logs everything else it does in the admin's name.
func (s *Service) actAs(r *http.Request, u User) (context.Context, error) {
	if actingClosed(r.Method, r.URL.Path) {
		return nil, errActingClosed
	}
	ctx := audit.WithActingAdmin(r.Context(), u.Acting.ID)
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return ctx, nil
	}
	if r.URL.Path == "/api/auth/acting/stop" || r.URL.Path == "/api/auth/logout" {
		return r.Context(), nil
	}
	return ctx, audit.Log(ctx, s.pool, u.ID, "acting_request", "user", u.ID, map[string]string{"method": r.Method, "path": r.URL.Path})
}

func (s *Service) handleStartActing(w http.ResponseWriter, r *http.Request) error {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return httpx.ErrUnauthorized
	}
	if err := s.StartActing(r.Context(), MustUser(r.Context()), c.Value, chi.URLParam(r, "id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Service) handleStopActing(w http.ResponseWriter, r *http.Request) error {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return httpx.ErrUnauthorized
	}
	if err := s.StopActing(r.Context(), c.Value); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
