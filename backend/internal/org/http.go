package org

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

func uid(r *http.Request) string { return auth.MustUser(r.Context()).ID }

func reply(w http.ResponseWriter, status int, v any, err error) error {
	if err != nil {
		return err
	}
	if v == nil {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	httpx.JSON(w, status, v)
	return nil
}

// kinds maps the path's plural to a kind.
var kinds = map[string]string{"universities": KindUniversity, "faculties": KindFaculty, "departments": KindDepartment, "batches": KindBatch}

// children: what each kind holds.
var children = map[string]string{"universities": "faculties", "faculties": "departments", "departments": "batches"}

// AdminRoutes mounts keeping the institution under /api/admin/org (admins only).
func (s *Service) AdminRoutes(r chi.Router) {
	r.Use(auth.RequireRole(auth.RoleAdmin))
	r.Method("GET", "/", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		t, err := s.Tree(r.Context())
		return reply(w, http.StatusOK, map[string]any{"universities": t}, err)
	}))
	r.Method("POST", "/universities", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in NodeInput
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		id, err := s.Create(r.Context(), uid(r), KindUniversity, "", in)
		return reply(w, http.StatusCreated, map[string]string{"id": id}, err)
	}))
	// A child: POST /universities/{id}/faculties, /faculties/{id}/departments, /departments/{id}/batches.
	r.Method("POST", "/{parent}/{id}/{child}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		child, ok := kinds[chi.URLParam(r, "child")]
		if !ok || children[chi.URLParam(r, "parent")] != chi.URLParam(r, "child") {
			return httpx.ErrNotFound
		}
		var in NodeInput
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		id, err := s.Create(r.Context(), uid(r), child, chi.URLParam(r, "id"), in)
		return reply(w, http.StatusCreated, map[string]string{"id": id}, err)
	}))
	r.Method("PATCH", "/{kind}/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		kind, ok := kinds[chi.URLParam(r, "kind")]
		if !ok {
			return httpx.ErrNotFound
		}
		var in NodeInput
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		return reply(w, 0, nil, s.Update(r.Context(), uid(r), kind, chi.URLParam(r, "id"), in))
	}))
	r.Method("DELETE", "/{kind}/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		kind, ok := kinds[chi.URLParam(r, "kind")]
		if !ok {
			return httpx.ErrNotFound
		}
		return reply(w, 0, nil, s.Delete(r.Context(), uid(r), kind, chi.URLParam(r, "id")))
	}))
	r.Method("GET", "/batches/{id}/members", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		list, err := s.Members(r.Context(), chi.URLParam(r, "id"))
		return reply(w, http.StatusOK, map[string]any{"members": list}, err)
	}))
	// Students by email, separated by new lines, commas or semicolons.
	r.Method("POST", "/batches/{id}/members", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Emails string `json:"emails"`
		}
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		list := strings.FieldsFunc(in.Emails, func(c rune) bool { return c == '\n' || c == ',' || c == ';' || c == '\r' || c == '\t' || c == ' ' })
		res, err := s.AddToBatch(r.Context(), uid(r), chi.URLParam(r, "id"), list)
		return reply(w, http.StatusOK, res, err)
	}))
	r.Method("GET", "/users/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		p, err := s.PlacementOf(r.Context(), chi.URLParam(r, "id"))
		return reply(w, http.StatusOK, p, err)
	}))
	r.Method("PUT", "/users/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in Placement
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		return reply(w, 0, nil, s.Place(r.Context(), uid(r), chi.URLParam(r, "id"), in))
	}))
}

// TeacherRoutes mounts linking batches to courses under /api/teacher.
func (s *Service) TeacherRoutes(r chi.Router) {
	r.Method("GET", "/batches", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		list, err := s.Batches(r.Context())
		return reply(w, http.StatusOK, map[string]any{"batches": list}, err)
	}))
	r.Method("GET", "/classrooms/{id}/batches", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		list, err := s.CourseBatches(r.Context(), uid(r), chi.URLParam(r, "id"))
		return reply(w, http.StatusOK, map[string]any{"batches": list}, err)
	}))
	r.Method("PUT", "/classrooms/{id}/batches/{batch}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		return reply(w, 0, nil, s.LinkBatch(r.Context(), uid(r), chi.URLParam(r, "id"), chi.URLParam(r, "batch"), true))
	}))
	r.Method("DELETE", "/classrooms/{id}/batches/{batch}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		return reply(w, 0, nil, s.LinkBatch(r.Context(), uid(r), chi.URLParam(r, "id"), chi.URLParam(r, "batch"), false))
	}))
}

// UserRoutes mounts a person's own place under /api.
func (s *Service) UserRoutes(r chi.Router) {
	r.Method("GET", "/my/org", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		m, err := s.Where(r.Context(), uid(r))
		return reply(w, http.StatusOK, m, err)
	}))
}
