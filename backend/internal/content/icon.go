package content

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/platform/picture"
)

// A classroom's icon (D-167): its owner uploads a small picture (at most
// 256 KB), re-encoded as a 128×128 JPEG so only its pixels are kept. Its
// teachers and students see it beside the classroom's name.

const (
	MaxIconUpload = 256 << 10
	iconSize      = 128
)

var (
	errIconTooBig = httpx.NewError(http.StatusRequestEntityTooLarge, "too_large", "icons must be 256 KB or smaller")
	errIconFormat = httpx.Invalid(map[string]string{"icon": "use a PNG, JPEG, WebP or GIF picture"})
	errIconPixels = httpx.Invalid(map[string]string{"icon": "that picture is too large; use one under 8000 × 8000 pixels"})
)

// SetIcon stores a classroom's new icon and returns its version.
func (s *Service) SetIcon(ctx context.Context, teacherID, classroomID string, r io.Reader) (string, error) {
	c, err := s.GetClassroom(ctx, teacherID, classroomID)
	if err != nil {
		return "", err
	}
	if c.Role != "owner" {
		return "", errOwnerOnly
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxIconUpload+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxIconUpload {
		return "", errIconTooBig
	}
	img, err := picture.Square(data, iconSize)
	switch {
	case errors.Is(err, picture.ErrFormat):
		return "", errIconFormat
	case errors.Is(err, picture.ErrPixels):
		return "", errIconPixels
	case err != nil:
		return "", err
	}
	sum := sha256.Sum256(img)
	version := hex.EncodeToString(sum[:6])
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO content.classroom_icons (classroom_id, image) VALUES ($1, $2)
			ON CONFLICT (classroom_id) DO UPDATE SET image = EXCLUDED.image, updated_at = now()`, c.ID, img); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE content.classrooms SET icon_version = $2 WHERE id = $1`, c.ID, version); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "classroom_icon_set", "classroom", c.ID, nil)
	})
	return version, err
}

// DeleteIcon removes a classroom's icon.
func (s *Service) DeleteIcon(ctx context.Context, teacherID, classroomID string) error {
	c, err := s.GetClassroom(ctx, teacherID, classroomID)
	if err != nil {
		return err
	}
	if c.Role != "owner" {
		return errOwnerOnly
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM content.classroom_icons WHERE classroom_id = $1`, c.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE content.classrooms SET icon_version = NULL WHERE id = $1`, c.ID); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "classroom_icon_deleted", "classroom", c.ID, nil)
	})
}

// Icon is a classroom's icon for someone who teaches it or is enrolled in
// it (also while waiting for approval); anyone else gets "not found".
func (s *Service) Icon(ctx context.Context, userID, classroomID string) ([]byte, string, error) {
	var img []byte
	var version string
	err := s.pool.QueryRow(ctx, `SELECT i.image, coalesce(c.icon_version, '') FROM content.classroom_icons i JOIN content.classrooms c ON c.id = i.classroom_id
		WHERE c.id::text = $1 AND (content.teaches(c.id, $2)
			OR EXISTS (SELECT 1 FROM content.enrolments e WHERE e.classroom_id = c.id AND e.user_id = $2 AND e.status IN ('active', 'pending')))`,
		classroomID, userID).Scan(&img, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", httpx.ErrNotFound
	}
	return img, version, err
}

func (s *Service) iconTeacherRoutes(r chi.Router) {
	r.Method("PUT", "/classrooms/{id}/icon", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		v, err := s.SetIcon(r.Context(), uid(r), chi.URLParam(r, "id"), http.MaxBytesReader(w, r.Body, MaxIconUpload+1))
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return errIconTooBig
			}
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"icon": v})
		return nil
	}))
	r.Method("DELETE", "/classrooms/{id}/icon", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		if err := s.DeleteIcon(r.Context(), uid(r), chi.URLParam(r, "id")); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}))
}

func (s *Service) iconRoutes(r chi.Router) {
	r.Method("GET", "/classrooms/{id}/icon", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		img, version, err := s.Icon(r.Context(), uid(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		h := w.Header()
		h.Set("Content-Type", "image/jpeg")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		h.Set("ETag", `"`+version+`"`)
		if r.URL.Query().Get("v") == version {
			h.Set("Cache-Control", "private, max-age=31536000, immutable")
		} else {
			h.Set("Cache-Control", "private, no-cache")
		}
		if r.Header.Get("If-None-Match") == `"`+version+`"` {
			w.WriteHeader(http.StatusNotModified)
			return nil
		}
		_, err = w.Write(img)
		return err
	}))
}
