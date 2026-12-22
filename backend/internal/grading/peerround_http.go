package grading

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// peerRoundRoutes are the teacher's peer review panel (D-207).
func (s *Service) peerRoundRoutes(r chi.Router) {
	r.Method("GET", "/peer-review/{kind}/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		v, err := s.RoundOf(r.Context(), uid(r), chi.URLParam(r, "kind"), chi.URLParam(r, "id"), r.URL.Query().Get("form"))
		return jsonOr(w, http.StatusOK, v, err)
	}))
	r.Method("PUT", "/peer-review/{kind}/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in RoundInput
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		v, err := s.SetRound(r.Context(), uid(r), chi.URLParam(r, "kind"), chi.URLParam(r, "id"), r.URL.Query().Get("form"), in)
		return jsonOr(w, http.StatusOK, v, err)
	}))
	r.Method("POST", "/peer-review/{kind}/{id}/allocate", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		v, err := s.Reshare(r.Context(), uid(r), chi.URLParam(r, "kind"), chi.URLParam(r, "id"), r.URL.Query().Get("form"))
		return jsonOr(w, http.StatusOK, v, err)
	}))
	r.Method("PUT", "/peer-marks/{id}/excluded", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Excluded bool `json:"excluded"`
		}
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		return done(w, s.ExcludeMark(r.Context(), uid(r), chi.URLParam(r, "id"), in.Excluded))
	}))
}

// myPeerRoundRoutes are a student's peer reviews (D-207).
func (s *Service) myPeerRoundRoutes(r chi.Router) {
	r.Method("GET", "/my/peer-rounds/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		v, err := s.MyRoundOf(r.Context(), uid(r), chi.URLParam(r, "id"))
		return jsonOr(w, http.StatusOK, v, err)
	}))
	r.Method("GET", "/my/peer-rounds/{id}/targets/{target}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		v, err := s.MyTargetWork(r.Context(), uid(r), chi.URLParam(r, "id"), chi.URLParam(r, "target"))
		return jsonOr(w, http.StatusOK, v, err)
	}))
	r.Method("PUT", "/my/peer-rounds/{id}/targets/{target}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in PeerInput
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		return done(w, s.ReviewTarget(r.Context(), uid(r), chi.URLParam(r, "id"), chi.URLParam(r, "target"), in))
	}))
}
