package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/ask"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/quiz"
)

// Files as quiz answers (D-181): checked by their bytes and stored in
// PostgreSQL, as in polls (D-40). One per question; a new one replaces it.

// SessionFileLimit is the room for one session's files, all students together.
const SessionFileLimit = 500 << 20

// fileAnswer makes sure a saved file answer is the student's own upload, and
// takes its name and size from there, not from the browser.
func fileAnswer(ctx context.Context, tx pgx.Tx, attemptID, questionID string, r *quiz.Response) error {
	if r.Input == nil || r.Input.File == nil {
		return nil
	}
	f := &ask.FileRef{}
	err := tx.QueryRow(ctx, `SELECT id::text, name, size, content_type FROM live.answer_files WHERE id::text=$1 AND attempt_id=$2 AND question_id=$3`,
		r.Input.File.ID, attemptID, questionID).Scan(&f.ID, &f.Name, &f.Size, &f.ContentType)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.Invalid(map[string]string{"response": "upload the file again"})
	}
	r.Input.File = f
	return err
}

// UploadAnswer stores a student's file and saves it as their answer.
func (s *Service) UploadAnswer(ctx context.Context, userID, attemptID, questionID, name, claimed string, body io.Reader) (ask.FileRef, error) {
	var ref ask.FileRef
	if !s.uploads.Allow(userID) {
		return ref, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many uploads; wait a moment")
	}
	// Read before the attempt is locked: a slow phone must not hold up its timers.
	data, err := io.ReadAll(io.LimitReader(body, ask.VideoMaxBytes+1))
	if err != nil {
		return ref, httpx.BadRequest("could not read the upload")
	}
	if len(data) == 0 {
		return ref, httpx.Invalid(map[string]string{"file": "the file is empty"})
	}
	_, err = s.change(ctx, attemptID, func(tx pgx.Tx, sess *Session, a *Attempt) error {
		if err := s.ownAttempt(userID, a); err != nil {
			return err
		}
		now := s.now()
		if !acceptsAnswers(a, now) {
			return errWrongState("time is up or the attempt is closed")
		}
		q, err := s.answerable(sess, a, questionID)
		if err != nil {
			return err
		}
		if !q.Type.IsMedia() {
			return httpx.BadRequest("this question doesn't take a file")
		}
		aq := q.Ask()
		if limit := ask.MaxBytes(aq); int64(len(data)) > limit {
			return httpx.Invalid(map[string]string{"file": fmt.Sprintf("the file is larger than %d MB", limit>>20)})
		}
		ref.Name, ref.Size = ask.CleanName(name), len(data)
		ct, ok := ask.AllowedFile(aq, ref.Name, http.DetectContentType(data), claimed)
		if !ok {
			return httpx.Invalid(map[string]string{"file": "this kind of file isn't accepted here"})
		}
		ref.ContentType = ct
		var used int64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(size), 0) FROM live.answer_files WHERE session_id=$1 AND NOT (attempt_id=$2 AND question_id=$3)`,
			sess.ID, a.ID, q.ID).Scan(&used); err != nil {
			return err
		}
		if used+int64(len(data)) > SessionFileLimit {
			return httpx.Conflict("this session has no room for more files; tell your teacher")
		}
		if err := tx.QueryRow(ctx, `INSERT INTO live.answer_files(session_id, attempt_id, question_id, name, content_type, size, data) VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (attempt_id, question_id) DO UPDATE SET id=gen_random_uuid(), name=EXCLUDED.name, content_type=EXCLUDED.content_type,
			size=EXCLUDED.size, data=EXCLUDED.data, created_at=now() RETURNING id::text`, sess.ID, a.ID, q.ID, ref.Name, ct, ref.Size, data).Scan(&ref.ID); err != nil {
			return err
		}
		raw, _ := json.Marshal(quiz.Response{Input: &ask.Answer{File: &ref}})
		_, err = tx.Exec(ctx, `INSERT INTO live.answers(attempt_id, question_id, student_number, response, client_seq, saved_at) VALUES ($1,$2,$3,$4,0,$5)
			ON CONFLICT (attempt_id, question_id) DO UPDATE SET response=EXCLUDED.response, saved_at=EXCLUDED.saved_at`, a.ID, q.ID, a.StudentNumber, raw, now)
		return err
	})
	return ref, err
}

// answerFile returns a file of an attempt to the student it belongs to, or
// to the teachers of its classroom.
func (s *Service) answerFile(ctx context.Context, userID, attemptID, fileID string) (ask.StoredFile, error) {
	var f ask.StoredFile
	var owner, classroom string
	err := s.pool.QueryRow(ctx, `SELECT f.name, f.content_type, f.data, a.user_id::text, s.classroom_id::text FROM live.answer_files f
		JOIN live.attempts a ON a.id=f.attempt_id JOIN live.sessions s ON s.id=f.session_id WHERE f.id::text=$1 AND f.attempt_id=$2`, fileID, attemptID).
		Scan(&f.Name, &f.ContentType, &f.Data, &owner, &classroom)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, httpx.ErrNotFound
	}
	if err != nil || owner == userID {
		return f, err
	}
	if ok, err := s.Teaches(ctx, classroom, userID); err != nil || !ok {
		return ask.StoredFile{}, httpx.ErrNotFound
	}
	return f, nil
}

func (s *Service) fileRoutes(r chi.Router) {
	r.Method("POST", "/attempts/{id}/files/{qid}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		r.Body = http.MaxBytesReader(w, r.Body, ask.VideoMaxBytes+1024)
		name, _ := url.QueryUnescape(r.Header.Get("X-File-Name"))
		ref, err := s.UploadAnswer(r.Context(), uid(r), pid(r), chi.URLParam(r, "qid"), name, r.Header.Get("Content-Type"), r.Body)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"value": ask.Answer{File: &ref}})
		return nil
	}))
	r.Method("GET", "/attempts/{id}/files/{file}", httpx.Handler(s.hAnswerFile))
}

func (s *Service) hAnswerFile(w http.ResponseWriter, r *http.Request) error {
	f, err := s.answerFile(r.Context(), uid(r), pid(r), chi.URLParam(r, "file"))
	if err != nil {
		return err
	}
	return f.Serve(w)
}
