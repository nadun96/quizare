package storage

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/platform/page"
)

// Deleting presentations to free space (D-202). Slides are what fills a
// database fastest, so the admin sees every presentation, largest first, and
// can delete the ones no longer needed. Only the file and the slide pictures
// go: titles, presenter notes, marks, ratings and who saw what stay, and the
// file can be uploaded again. Slides of a meeting or a tutoring session have
// nothing else to keep, so those go altogether. What is on a screen right now
// is left alone; one put up over 12 hours ago was only never taken down.

// SlideSet is a presentation with slides on the server.
type SlideSet struct {
	Kind    string    `json:"kind"` // lecture, group, poll, meeting or tutoring
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	In      string    `json:"in"`      // the group task, poll or meeting it's in
	Course  string    `json:"course"`  // "" outside a course
	Teacher string    `json:"teacher"` // whose lecture, course, poll or slides
	Slides  int       `json:"slides"`
	Bytes   int64     `json:"bytes"`
	At      time.Time `json:"at"` // uploaded
	Live    bool      `json:"live"`
}

// SlideSorts: largest first by default.
var SlideSorts = page.Sorts{"bytes": "x.bytes", "at": "x.at", "title": "lower(x.title)", "teacher": "lower(x.teacher)", "course": "lower(x.course)"}

const slideSets = `(
	SELECT 'lecture' AS kind, p.id::text AS id, p.title, '' AS "in", c.name AS course, coalesce(u.name, '') AS teacher, z.n AS slides, z.bytes, z.at,
		EXISTS (SELECT 1 FROM presentation.lives l WHERE l.presentation_id = p.id AND l.ended_at IS NULL AND l.started_at > now() - interval '12 hours') AS live
	FROM presentation.presentations p
	JOIN LATERAL (SELECT count(s.n)::int AS n, max(f.created_at) AS at,
			coalesce(sum(octet_length(s.image)), 0) + (SELECT coalesce(sum(octet_length(g.pdf)), 0) FROM presentation.files g WHERE g.presentation_id = p.id) AS bytes
		FROM presentation.files f LEFT JOIN presentation.slides s ON s.presentation_id = f.presentation_id AND s.version = f.version
		WHERE f.presentation_id = p.id) z ON z.at IS NOT NULL
	JOIN content.topics tp ON tp.id = p.topic_id JOIN content.modules m ON m.id = tp.module_id JOIN content.classrooms c ON c.id = m.classroom_id
	LEFT JOIN auth.users u ON u.id = p.teacher_id
	UNION ALL
	SELECT 'group', x.id::text, x.title, t.title, c.name, coalesce(u.name, ''), z.n, z.bytes, x.updated_at,
		EXISTS (SELECT 1 FROM grading.pres_stage st WHERE st.submission_id = x.id AND st.started_at > now() - interval '12 hours')
	FROM grading.pres_submissions x
	JOIN LATERAL (SELECT count(*)::int AS n, sum(octet_length(s.image)) AS bytes FROM grading.pres_slides s WHERE s.submission_id = x.id) z ON z.n > 0
	JOIN grading.pres_tasks t ON t.id = x.task_id JOIN content.classrooms c ON c.id = t.classroom_id
	LEFT JOIN auth.users u ON u.id = c.teacher_id
	UNION ALL
	SELECT 'poll', x.id::text, x.title, p.title, coalesce(c.name, ''), coalesce(u.name, ''), z.n, z.bytes, x.updated_at,
		EXISTS (SELECT 1 FROM poll.stage st WHERE st.submission_id = x.id AND st.started_at > now() - interval '12 hours')
	FROM poll.submissions x
	JOIN LATERAL (SELECT count(*)::int AS n, sum(octet_length(s.image)) AS bytes FROM poll.submission_slides s WHERE s.submission_id = x.id) z ON z.n > 0
	JOIN poll.polls p ON p.id = x.poll_id
	LEFT JOIN content.classrooms c ON c.id = p.classroom_id LEFT JOIN auth.users u ON u.id = p.teacher_id
	UNION ALL
	SELECT d.kind, d.id::text, d.title, coalesce(mt.title, ''), coalesce(c.name, ''), coalesce(u.name, ''), z.n, z.bytes, d.created_at,
		EXISTS (SELECT 1 FROM deck.screens sc WHERE sc.deck_id = d.id AND sc.started_at > now() - interval '12 hours')
	FROM deck.decks d
	JOIN LATERAL (SELECT count(*)::int AS n, sum(octet_length(s.image)) AS bytes FROM deck.slides s WHERE s.deck_id = d.id) z ON z.n > 0
	LEFT JOIN meet.meetings mt ON d.kind = 'meeting' AND mt.id = d.room_id
	LEFT JOIN deck.rooms r ON r.kind = d.kind AND r.room_id = d.room_id
	LEFT JOIN content.classrooms c ON c.id = coalesce(mt.classroom_id, r.classroom_id)
	LEFT JOIN auth.users u ON u.id = d.owner_id
) x`

const slideCols = `x.kind, x.id, x.title, x."in", x.course, x.teacher, x.slides, x.bytes, x.at, x.live`

func scanSlideSet(r pgx.CollectableRow) (SlideSet, error) {
	var x SlideSet
	return x, r.Scan(&x.Kind, &x.ID, &x.Title, &x.In, &x.Course, &x.Teacher, &x.Slides, &x.Bytes, &x.At, &x.Live)
}

// SlideSets lists a page of the presentations on the server, with how many
// match and the space those take.
func (s *Service) SlideSets(ctx context.Context, kind string, p page.Request) ([]SlideSet, Freed, error) {
	const where = ` WHERE ($1 = '' OR x.kind = $1) AND ($2 = '' OR x.title ILIKE $2 OR x."in" ILIKE $2 OR x.course ILIKE $2 OR x.teacher ILIKE $2)`
	var all Freed
	if err := s.pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(x.bytes), 0)::bigint FROM `+slideSets+where, kind, p.Like()).Scan(&all.Items, &all.Bytes); err != nil {
		return nil, all, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+slideCols+` FROM `+slideSets+where+p.OrderBy(SlideSorts, "x.id")+p.Limit(), kind, p.Like())
	if err != nil {
		return nil, all, err
	}
	list, err := pgx.CollectRows(rows, scanSlideSet)
	if list == nil {
		list = []SlideSet{}
	}
	return list, all, err
}

const maxSlideDelete = 200

// how each kind's slides go; $1 is the presentation.
var slideDeletes = map[string][]string{
	"lecture": {
		`UPDATE presentation.lives SET ended_at = now() WHERE presentation_id = $1 AND ended_at IS NULL`,
		`DELETE FROM presentation.files WHERE presentation_id = $1`,
		// The version stays: a new file gets the next one, so no browser shows an old slide.
		`UPDATE presentation.presentations SET status = 'draft', updated_at = now() WHERE id = $1`,
	},
	"group": {
		`DELETE FROM grading.pres_stage WHERE submission_id = $1`,
		`DELETE FROM grading.pres_slides WHERE submission_id = $1`,
		`UPDATE grading.pres_submissions SET files_removed = true, ready = false, allowed_at = NULL, updated_at = now() WHERE id = $1`,
	},
	"poll": {
		`DELETE FROM poll.stage WHERE submission_id = $1`,
		`DELETE FROM poll.submission_slides WHERE submission_id = $1`,
		`UPDATE poll.submissions SET slides = 0, ready = false, updated_at = now() WHERE id = $1`, // 0 slides: deleted
	},
	"meeting":  {`DELETE FROM deck.decks WHERE id = $1`},
	"tutoring": {`DELETE FROM deck.decks WHERE id = $1`},
}

// DeleteSlides deletes presentations' files and slides, and says what went.
// Those on a screen now are skipped.
func (s *Service) DeleteSlides(ctx context.Context, actorID string, ids []string) (Freed, int, error) {
	var f Freed
	skipped := 0
	if len(ids) == 0 || len(ids) > maxSlideDelete {
		return f, 0, httpx.BadRequest(fmt.Sprintf("choose 1 to %d presentations", maxSlideDelete))
	}
	rows, err := s.pool.Query(ctx, `SELECT `+slideCols+` FROM `+slideSets+` WHERE x.id = ANY($1)`, ids)
	if err != nil {
		return f, 0, err
	}
	list, err := pgx.CollectRows(rows, scanSlideSet)
	if err != nil {
		return f, 0, err
	}
	for _, x := range list {
		if x.Live {
			skipped++
			continue
		}
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			for _, q := range slideDeletes[x.Kind] {
				if _, err := tx.Exec(ctx, q, x.ID); err != nil {
					return err
				}
			}
			return audit.Log(ctx, tx, actorID, "slides_deleted", "presentation", x.ID, map[string]any{"kind": x.Kind, "title": x.Title, "bytes": x.Bytes})
		})
		if err != nil {
			return f, skipped, err
		}
		f.Items++
		f.Bytes += x.Bytes
	}
	return f, skipped, nil
}

func (s *Service) handleSlideSets(w http.ResponseWriter, r *http.Request) error {
	p := page.Parse(r, SlideSorts, "bytes", true)
	list, all, err := s.SlideSets(r.Context(), r.URL.Query().Get("kind"), p)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"presentations": list, "total": all.Items, "bytes": all.Bytes, "page": p.Page, "size": p.Size})
	return nil
}
