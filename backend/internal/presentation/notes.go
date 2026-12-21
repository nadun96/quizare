package presentation

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Presenter notes (D-200): what the teacher wants to say on each slide. Only
// the presentation's teachers read them; no student route, the live socket or
// the screen view carries them.

const maxNote = 5000

// Note is what the teacher wrote for slide N. After a shorter file is
// uploaded, N can be past the last slide: those are kept until deleted.
type Note struct {
	N    int    `json:"n"`
	Text string `json:"text"`
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func readNotes(ctx context.Context, q querier, id string) ([]Note, error) {
	rows, err := q.Query(ctx, `SELECT n, text FROM presentation.notes WHERE presentation_id=$1 ORDER BY n`, id)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Note])
	if out == nil {
		out = []Note{}
	}
	return out, err
}

// Notes lists a presentation's notes, for its teachers.
func (s *Service) Notes(ctx context.Context, teacherID, id string) ([]Note, error) {
	if _, err := s.owned(ctx, teacherID, id); err != nil {
		return nil, err
	}
	return readNotes(ctx, s.pool, id)
}

// SetNote writes slide n's note; an empty one deletes it.
func (s *Service) SetNote(ctx context.Context, teacherID, id string, n int, text string) (Note, error) {
	p, err := s.owned(ctx, teacherID, id)
	if err != nil {
		return Note{}, err
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		_, err := s.pool.Exec(ctx, `DELETE FROM presentation.notes WHERE presentation_id=$1 AND n=$2`, id, n)
		return Note{N: n}, err
	}
	if n < 1 || n > p.Slides {
		return Note{}, httpx.ErrNotFound
	}
	if runes(text) > maxNote || strings.ContainsRune(text, 0) {
		return Note{}, httpx.Invalid(map[string]string{"text": "a note of at most 5000 characters"})
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO presentation.notes(presentation_id, n, text) VALUES ($1,$2,$3)
		ON CONFLICT (presentation_id, n) DO UPDATE SET text=EXCLUDED.text, updated_at=now()`, id, n, text)
	return Note{N: n, Text: text}, err
}

// carryNotes finds each note's place in a new file. A note goes with its
// slide where the slide's own text shows, without doubt, where it went;
// otherwise it keeps its number. Two that meet on a slide are joined.
func carryNotes(notes []Note, before, after []Slide) []Note {
	places := func(slides []Slide) map[string][]int {
		m := map[string][]int{}
		for _, sl := range slides {
			if sl.Text != "" {
				m[sl.Text] = append(m[sl.Text], sl.N)
			}
		}
		return m
	}
	was, is := places(before), places(after)
	textOf := map[int]string{}
	for _, sl := range before {
		textOf[sl.N] = sl.Text
	}
	var out []Note
	at := map[int]int{}
	for _, note := range notes {
		if t := textOf[note.N]; len(was[t]) == 1 && len(is[t]) == 1 {
			note.N = is[t][0]
		}
		if i, ok := at[note.N]; ok {
			if joined := out[i].Text + "\n\n" + note.Text; runes(joined) <= maxNote {
				out[i].Text = joined
				continue
			}
			// Too long together: the first free number, so nothing is lost.
			for n := 1; n <= MaxSlides; n++ {
				if _, used := at[n]; !used {
					note.N = n
					break
				}
			}
		}
		at[note.N] = len(out)
		out = append(out, note)
	}
	return out
}

// moveNotes carries the notes over to a new version, before the old slides go.
func moveNotes(ctx context.Context, tx pgx.Tx, id string, from, to int) error {
	notes, err := readNotes(ctx, tx, id)
	if err != nil || len(notes) == 0 {
		return err
	}
	before, err := readSlides(ctx, tx, id, from)
	if err != nil {
		return err
	}
	after, err := readSlides(ctx, tx, id, to)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM presentation.notes WHERE presentation_id=$1`, id); err != nil {
		return err
	}
	for _, n := range carryNotes(notes, before, after) {
		if _, err := tx.Exec(ctx, `INSERT INTO presentation.notes(presentation_id, n, text) VALUES ($1,$2,$3)`, id, n.N, n.Text); err != nil {
			return err
		}
	}
	return nil
}
