package deck

import (
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

const maxDeckBytes = 100 << 20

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

// roomKind maps the path's word to a kind.
func roomKind(r *http.Request) string {
	switch chi.URLParam(r, "kind") {
	case "meetings":
		return KindMeeting
	case "tutoring":
		return KindTutoring
	}
	return ""
}

// Routes mounts the rooms' slides under /api (signed in).
func (s *Service) Routes(r chi.Router) {
	r.Route("/rooms/{kind}/{id}", func(r chi.Router) {
		r.Method("GET", "/slides", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			v, err := s.View(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id"))
			return reply(w, http.StatusOK, v, err)
		}))
		r.Method("PUT", "/slides", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			var in RoomSettings
			if err := httpx.Decode(w, r, &in); err != nil {
				return err
			}
			v, err := s.Configure(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id"), in)
			return reply(w, http.StatusOK, v, err)
		}))
		r.Method("GET", "/screen", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			sc, err := s.ScreenOf(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id"))
			return reply(w, http.StatusOK, map[string]any{"screen": sc}, err)
		}))
		r.Method("PUT", "/screen", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			var in ShowInput
			if err := httpx.Decode(w, r, &in); err != nil {
				return err
			}
			sc, err := s.Show(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id"), in)
			return reply(w, http.StatusOK, map[string]any{"screen": sc}, err)
		}))
		r.Method("DELETE", "/screen", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			return reply(w, 0, nil, s.Stop(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id")))
		}))
		r.Method("PUT", "/screen/slide", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			var in struct {
				N int `json:"n"`
			}
			if err := httpx.Decode(w, r, &in); err != nil {
				return err
			}
			sc, err := s.Turn(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id"), in.N)
			return reply(w, http.StatusOK, map[string]any{"screen": sc}, err)
		}))
		r.Method("POST", "/decks", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			var in DeckInput
			if err := httpx.Decode(w, r, &in); err != nil {
				return err
			}
			d, err := s.StartDeck(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id"), in)
			return reply(w, http.StatusCreated, d, err)
		}))
		r.Method("GET", "/presentations", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			list, err := s.Presentations(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id"))
			return reply(w, http.StatusOK, map[string]any{"presentations": list}, err)
		}))
		r.Method("POST", "/decks/from-presentation", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			var in struct {
				PresentationID string `json:"presentation_id"`
			}
			if err := httpx.Decode(w, r, &in); err != nil {
				return err
			}
			d, err := s.FromPresentation(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id"), in.PresentationID)
			return reply(w, http.StatusCreated, d, err)
		}))
		// PowerPoint in, PDF out, through the room's teacher's Google Drive.
		r.Method("POST", "/decks/convert", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
			r.Body = http.MaxBytesReader(w, r.Body, maxDeckBytes+1024)
			name, _ := url.QueryUnescape(r.Header.Get("X-File-Name"))
			data, err := io.ReadAll(r.Body)
			if err != nil {
				return httpx.Invalid(map[string]string{"file": "a presentation of at most 100 MB"})
			}
			pdf, err := s.Convert(r.Context(), uid(r), roomKind(r), chi.URLParam(r, "id"), name, data)
			if err != nil {
				return err
			}
			h := w.Header()
			h.Set("Content-Type", "application/pdf")
			h.Set("Content-Disposition", `attachment; filename="`+strings.TrimSuffix(path.Base(name), path.Ext(name))+`.pdf"`)
			h.Set("Cache-Control", "private, no-store")
			_, err = w.Write(pdf)
			return err
		}))
	})
	r.Method("PUT", "/decks/{id}/slides/{n}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		r.Body = http.MaxBytesReader(w, r.Body, maxSlideBytes+64<<10)
		if err := r.ParseMultipartForm(maxSlideBytes + 64<<10); err != nil {
			return httpx.Invalid(map[string]string{"image": "a JPEG picture of at most 1 MB"})
		}
		defer r.MultipartForm.RemoveAll()
		f, _, err := r.FormFile("image")
		if err != nil {
			return httpx.Invalid(map[string]string{"image": "send the slide as image"})
		}
		defer f.Close()
		img, err := io.ReadAll(io.LimitReader(f, maxSlideBytes+1))
		if err != nil {
			return err
		}
		n, _ := strconv.Atoi(chi.URLParam(r, "n"))
		return reply(w, 0, nil, s.PutSlide(r.Context(), uid(r), chi.URLParam(r, "id"), n, img, r.FormValue("text")))
	}))
	r.Method("GET", "/decks/{id}/slides/{n}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		n, _ := strconv.Atoi(chi.URLParam(r, "n"))
		img, err := s.Slide(r.Context(), uid(r), chi.URLParam(r, "id"), n)
		if err != nil {
			return err
		}
		h := w.Header()
		h.Set("Content-Type", "image/jpeg")
		h.Set("Content-Length", strconv.Itoa(len(img)))
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		h.Set("Cache-Control", "private, max-age=3600") // a deck's slides never change
		h.Set("X-Content-Type-Options", "nosniff")
		_, err = w.Write(img)
		return err
	}))
	r.Method("POST", "/decks/{id}/finish", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		d, err := s.FinishDeck(r.Context(), uid(r), chi.URLParam(r, "id"))
		return reply(w, http.StatusOK, d, err)
	}))
	r.Method("DELETE", "/decks/{id}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		return reply(w, 0, nil, s.DeleteDeck(r.Context(), uid(r), chi.URLParam(r, "id")))
	}))
}
