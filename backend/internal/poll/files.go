package poll

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/ask"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Upload stores a file answer for the caller, replacing any earlier one.
func (s *Service) Upload(ctx context.Context, code, questionID string, c Caller, name, claimedType string, body io.Reader) (FileRef, error) {
	p, q, pid, err := s.answerTarget(ctx, code, questionID, c)
	if err != nil {
		return FileRef{}, err
	}
	if !q.Type.IsMedia() {
		return FileRef{}, httpx.BadRequest("this question doesn't take a file")
	}
	if !s.uploads.Allow(pid) {
		return FileRef{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many uploads; wait a moment")
	}
	limit := ask.MaxBytes(q)
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return FileRef{}, httpx.BadRequest("could not read the upload")
	}
	if len(data) == 0 {
		return FileRef{}, httpx.Invalid(map[string]string{"file": "the file is empty"})
	}
	if int64(len(data)) > limit {
		return FileRef{}, httpx.Invalid(map[string]string{"file": fmt.Sprintf("the file is larger than %d MB", limit>>20)})
	}
	name = ask.CleanName(name)
	ct, ok := ask.AllowedFile(q, name, http.DetectContentType(data), claimedType)
	if !ok {
		return FileRef{}, httpx.Invalid(map[string]string{"file": "this kind of file isn't accepted here"})
	}
	var used int64
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(sum(size), 0) FROM poll.files WHERE poll_id=$1 AND NOT (participant_id=$2 AND question_id=$3)`,
		p.ID, pid, q.ID).Scan(&used); err != nil {
		return FileRef{}, err
	}
	if used+int64(len(data)) > PollStorageLimit {
		return FileRef{}, httpx.Conflict("this poll has no room for more files")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return FileRef{}, err
	}
	defer tx.Rollback(ctx)
	ref := FileRef{Name: name, Size: len(data), ContentType: ct}
	if err := tx.QueryRow(ctx, `INSERT INTO poll.files (poll_id, question_id, participant_id, name, content_type, size, data) VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (question_id, participant_id) DO UPDATE SET id=gen_random_uuid(), name=EXCLUDED.name, content_type=EXCLUDED.content_type,
		size=EXCLUDED.size, data=EXCLUDED.data, created_at=now() RETURNING id`, p.ID, q.ID, pid, name, ct, len(data), data).Scan(&ref.ID); err != nil {
		return FileRef{}, err
	}
	raw, _ := json.Marshal(Answer{File: &ref})
	if _, err := tx.Exec(ctx, `INSERT INTO poll.responses (participant_id, question_id, poll_id, value, updated_at) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (participant_id, question_id) DO UPDATE SET value=EXCLUDED.value, updated_at=EXCLUDED.updated_at`, pid, q.ID, p.ID, raw, s.now()); err != nil {
		return FileRef{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return FileRef{}, err
	}
	s.hub.markDirty(p.ID, q.ID)
	return ref, nil
}

type StoredFile = ask.StoredFile

// GetFile returns a file answer to the poll's owner.
func (s *Service) GetFile(ctx context.Context, teacherID, pollID, fileID string) (StoredFile, error) {
	if _, err := s.ownedPoll(ctx, teacherID, pollID); err != nil {
		return StoredFile{}, err
	}
	var f StoredFile
	err := s.pool.QueryRow(ctx, `SELECT name, content_type, data FROM poll.files WHERE id=$1 AND poll_id=$2`, fileID, pollID).Scan(&f.Name, &f.ContentType, &f.Data)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, httpx.ErrNotFound
	}
	return f, err
}

// Clean-up (PL-FR-06): the admin can free the space taken by uploaded files
// of polls closed before a date. Answers stay, marked "removed", so results
// still count them.
const oldFiles = `FROM poll.files f JOIN poll.polls p ON p.id = f.poll_id WHERE p.status = 'closed' AND p.closed_at < $1`

// PreviewOldFiles counts what DeleteOldFiles would remove.
func (s *Service) PreviewOldFiles(ctx context.Context, before time.Time) (int, int64, error) {
	var n int
	var bytes int64
	err := s.pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(f.size), 0) `+oldFiles, before).Scan(&n, &bytes)
	return n, bytes, err
}

// DeleteOldFiles removes those files and marks their answers.
func (s *Service) DeleteOldFiles(ctx context.Context, before time.Time) (int, int64, error) {
	var n int
	var bytes int64
	err := s.pool.QueryRow(ctx, `WITH gone AS (
			DELETE FROM poll.files f USING poll.polls p
			WHERE p.id = f.poll_id AND p.status = 'closed' AND p.closed_at < $1
			RETURNING f.participant_id, f.question_id, f.size),
		marked AS (
			UPDATE poll.responses r SET value = jsonb_set(r.value, '{file,removed}', 'true')
			FROM gone g WHERE r.participant_id = g.participant_id AND r.question_id = g.question_id AND r.value ? 'file')
		SELECT count(*), coalesce(sum(size), 0) FROM gone`, before).Scan(&n, &bytes)
	return n, bytes, err
}
