// Package deck puts slides on the screen of a meeting or a tutoring session
// (D-170). The room's teacher shows one of their presentations (its slides
// are copied in) or uploads a PDF or PowerPoint file, which the browser turns
// into slide pictures as for presentations (D-76). Students may upload their
// own when the teacher allows it, and present them once the teacher hands
// them the controls. Everyone in the room follows the slide on the screen;
// the teacher can always turn the slides, take over or stop.
//
// Who is in a room is the room's own business: a meeting's host, and those
// who may join it (D-69); a tutoring session's classroom, registered by its
// teacher, since tutoring keeps its sessions apart (D-59). Like the archive
// (D-149), it reads other modules' tables for that.
package deck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

const (
	KindMeeting  = "meeting"
	KindTutoring = "tutoring"

	maxUploadSlides = 100
	maxSlideBytes   = 1 << 20
	// RoomStorageLimit is what one room's slides may take, all decks together.
	RoomStorageLimit = 300 << 20
)

var (
	errNoRoom       = httpx.ErrNotFound
	errNotTeacher   = httpx.NewError(http.StatusForbidden, "not_teacher", "only the room's teacher can do that")
	errNoUploads    = httpx.NewError(http.StatusForbidden, "no_uploads", "your teacher hasn't asked for slides from students here")
	errNotPresenter = httpx.NewError(http.StatusForbidden, "not_presenting", "you aren't presenting now")
)

// SlideConverter turns a PowerPoint file into a PDF through a teacher's Google Drive.
type SlideConverter func(ctx context.Context, teacherID, name string, data []byte) ([]byte, error)

// Service keeps the rooms' slides.
type Service struct {
	pool    *pgxpool.Pool
	convert SlideConverter
}

// NewService makes the service.
func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// SetSlideConverter gives the service the Drive conversion.
func (s *Service) SetSlideConverter(f SlideConverter) { s.convert = f }

// room is a room as seen by one person.
type room struct {
	kind, id    string
	classroomID *string
	teacherID   string // whose Drive converts PowerPoint
	controller  bool   // may show, turn, hand over and stop
	studentDeck bool   // students may upload their own
	registered  bool   // a tutoring session's room exists
}

// roomFor finds the room and what userID may do in it; anyone who may not
// take part gets "not found".
func (s *Service) roomFor(ctx context.Context, userID, kind, id string) (room, error) {
	r := room{kind: kind, id: id}
	if !isUUID(id) {
		return r, errNoRoom
	}
	var deckRow struct {
		classroom *string
		students  bool
	}
	err := s.pool.QueryRow(ctx, `SELECT classroom_id::text, student_decks FROM deck.rooms WHERE kind = $1 AND room_id = $2`, kind, id).
		Scan(&deckRow.classroom, &deckRow.students)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return r, err
	default:
		r.registered, r.studentDeck = true, deckRow.students
	}
	switch kind {
	case KindMeeting:
		var host, status string
		err := s.pool.QueryRow(ctx, `SELECT host_id::text, classroom_id::text, status FROM meet.meetings WHERE id = $1`, id).Scan(&host, &r.classroomID, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return r, errNoRoom
		}
		if err != nil {
			return r, err
		}
		r.teacherID = host
		if host == userID {
			r.controller = true
			return r, nil
		}
		if status != "open" {
			return r, errNoRoom
		}
		if r.classroomID == nil {
			return r, nil // anyone signed in with the link (D-69)
		}
		ok, err := s.inClassroom(ctx, *r.classroomID, userID)
		if err != nil || !ok {
			return r, firstErr(err, errNoRoom)
		}
		return r, nil
	case KindTutoring:
		if !r.registered || deckRow.classroom == nil {
			return r, errNoRoom
		}
		r.classroomID = deckRow.classroom
		var teaches bool
		if err := s.pool.QueryRow(ctx, `SELECT content.teaches($1::uuid, $2::uuid), (SELECT teacher_id::text FROM content.classrooms WHERE id = $1::uuid)`,
			*r.classroomID, userID).Scan(&teaches, &r.teacherID); err != nil {
			return r, err
		}
		if teaches {
			r.controller = true
			return r, nil
		}
		ok, err := s.inClassroom(ctx, *r.classroomID, userID)
		if err != nil || !ok {
			return r, firstErr(err, errNoRoom)
		}
		return r, nil
	}
	return r, errNoRoom
}

func firstErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// inClassroom: an active student or a teacher of it.
func (s *Service) inClassroom(ctx context.Context, classroomID, userID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT content.teaches($1::uuid, $2::uuid)
		OR EXISTS (SELECT 1 FROM content.enrolments WHERE classroom_id = $1::uuid AND user_id = $2::uuid AND status = 'active')`, classroomID, userID).Scan(&ok)
	return ok, err
}

func isUUID(v string) bool {
	if len(v) != 36 {
		return false
	}
	for i, c := range v {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'):
			return false
		}
	}
	return true
}

// Register opens a tutoring session's room for its classroom, by a teacher
// of that classroom; settings say whether students may upload.
type RoomSettings struct {
	ClassroomID  string `json:"classroom_id"`  // a tutoring session's classroom, when registering it
	StudentDecks *bool  `json:"student_decks"` // students may upload their own slides
}

// Configure registers a tutoring room or changes a room's settings.
func (s *Service) Configure(ctx context.Context, userID, kind, id string, in RoomSettings) (RoomView, error) {
	if kind == KindTutoring {
		if !isUUID(id) {
			return RoomView{}, errNoRoom
		}
		var current *string
		_ = s.pool.QueryRow(ctx, `SELECT classroom_id::text FROM deck.rooms WHERE kind = $1 AND room_id = $2`, kind, id).Scan(&current)
		classroom := in.ClassroomID
		if current != nil {
			classroom = *current // a room stays with its classroom
		}
		if !isUUID(classroom) {
			return RoomView{}, httpx.Invalid(map[string]string{"classroom_id": "the session's classroom"})
		}
		var teaches bool
		if err := s.pool.QueryRow(ctx, `SELECT content.teaches($1::uuid, $2::uuid)`, classroom, userID).Scan(&teaches); err != nil {
			return RoomView{}, err
		}
		if !teaches {
			return RoomView{}, errNoRoom
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO deck.rooms (kind, room_id, classroom_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, kind, id, classroom); err != nil {
			return RoomView{}, err
		}
	}
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return RoomView{}, err
	}
	if !r.controller {
		return RoomView{}, errNotTeacher
	}
	if in.StudentDecks != nil {
		if _, err := s.pool.Exec(ctx, `INSERT INTO deck.rooms (kind, room_id, classroom_id, student_decks) VALUES ($1, $2, $3, $4)
			ON CONFLICT (kind, room_id) DO UPDATE SET student_decks = $4, updated_at = now()`, kind, id, r.classroomID, *in.StudentDecks); err != nil {
			return RoomView{}, err
		}
	}
	return s.View(ctx, userID, kind, id)
}

// Deck is a set of slides in a room.
type Deck struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	FileName  string    `json:"file_name"`
	Slides    int       `json:"slides"`
	Ready     bool      `json:"ready"`
	OwnerID   string    `json:"owner_id"`
	Owner     string    `json:"owner"`
	Mine      bool      `json:"mine"`
	CreatedAt time.Time `json:"created_at"`
}

const deckCols = `d.id::text, d.title, d.file_name, d.slides, d.ready, coalesce(d.owner_id::text, ''), coalesce(u.name, ''), d.created_at`
const deckFrom = ` FROM deck.decks d LEFT JOIN auth.users u ON u.id = d.owner_id`

func scanDeck(r pgx.Row, me string) (Deck, error) {
	var d Deck
	err := r.Scan(&d.ID, &d.Title, &d.FileName, &d.Slides, &d.Ready, &d.OwnerID, &d.Owner, &d.CreatedAt)
	d.Mine = d.OwnerID == me
	return d, err
}

// Screen is what's on a room's screen.
type Screen struct {
	DeckID        string `json:"deck_id"`
	Title         string `json:"title"`
	Owner         string `json:"owner"`
	Slide         int    `json:"slide"`
	Slides        int    `json:"slides"`
	PresenterName string `json:"presenter_name,omitempty"` // empty: the teacher
	Presenting    bool   `json:"presenting"`               // the one asking turns the slides
	Mine          bool   `json:"mine"`                     // the asking person's own slides
}

func (s *Service) screen(ctx context.Context, kind, id, me string) (*Screen, error) {
	var sc Screen
	var presenter, owner *string
	err := s.pool.QueryRow(ctx, `SELECT d.id::text, d.title, coalesce(o.name, ''), d.owner_id::text, sc.slide, d.slides, sc.presenter::text, coalesce(p.name, '')
		FROM deck.screens sc JOIN deck.decks d ON d.id = sc.deck_id
		LEFT JOIN auth.users o ON o.id = d.owner_id LEFT JOIN auth.users p ON p.id = sc.presenter
		WHERE sc.kind = $1 AND sc.room_id = $2`, kind, id).
		Scan(&sc.DeckID, &sc.Title, &sc.Owner, &owner, &sc.Slide, &sc.Slides, &presenter, &sc.PresenterName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sc.Presenting = presenter != nil && *presenter == me
	sc.Mine = owner != nil && *owner == me
	return &sc, nil
}

// RoomView is a room's slides as one person sees them.
type RoomView struct {
	CanControl   bool    `json:"can_control"`
	StudentDecks bool    `json:"student_decks"`
	CanUpload    bool    `json:"can_upload"`
	CanConvert   bool    `json:"can_convert"`
	Screen       *Screen `json:"screen"`
	Decks        []Deck  `json:"decks"` // all of them for the teacher; one's own for a student
}

// View is the room's slides for userID.
func (s *Service) View(ctx context.Context, userID, kind, id string) (RoomView, error) {
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return RoomView{}, err
	}
	v := RoomView{CanControl: r.controller, StudentDecks: r.studentDeck, CanUpload: r.controller || r.studentDeck, CanConvert: s.convert != nil, Decks: []Deck{}}
	if v.Screen, err = s.screen(ctx, kind, id, userID); err != nil {
		return v, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+deckCols+deckFrom+` WHERE d.kind = $1 AND d.room_id = $2 AND ($3 OR d.owner_id = $4::uuid) ORDER BY d.created_at`,
		kind, id, r.controller, userID)
	if err != nil {
		return v, err
	}
	v.Decks, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Deck, error) { return scanDeck(row, userID) })
	return v, err
}

// ScreenOf is just the screen, for following it.
func (s *Service) ScreenOf(ctx context.Context, userID, kind, id string) (*Screen, error) {
	if _, err := s.roomFor(ctx, userID, kind, id); err != nil {
		return nil, err
	}
	return s.screen(ctx, kind, id, userID)
}

// DeckInput starts a deck; its slides come next.
type DeckInput struct {
	Title    string `json:"title"`
	FileName string `json:"file_name"`
	Slides   int    `json:"slides"`
}

// StartDeck readies a new deck in the room for its slides.
func (s *Service) StartDeck(ctx context.Context, userID, kind, id string, in DeckInput) (Deck, error) {
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return Deck{}, err
	}
	if !r.controller && !r.studentDeck {
		return Deck{}, errNoUploads
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		in.Title = strings.TrimSpace(strings.TrimSuffix(in.FileName, fileExt(in.FileName)))
	}
	bad := map[string]string{}
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 200 {
		bad["title"] = "a title of at most 200 characters"
	}
	if in.Slides < 1 || in.Slides > maxUploadSlides {
		bad["slides"] = fmt.Sprintf("1 to %d slides", maxUploadSlides)
	}
	if rs := []rune(in.FileName); len(rs) > 200 {
		in.FileName = string(rs[:200])
	}
	if len(bad) > 0 {
		return Deck{}, httpx.Invalid(bad)
	}
	var did string
	if err := s.pool.QueryRow(ctx, `INSERT INTO deck.decks (kind, room_id, owner_id, title, file_name, slides) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`,
		kind, id, userID, in.Title, in.FileName, in.Slides).Scan(&did); err != nil {
		return Deck{}, err
	}
	return scanDeck(s.pool.QueryRow(ctx, `SELECT `+deckCols+deckFrom+` WHERE d.id = $1`, did), userID)
}

func fileExt(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i:]
	}
	return ""
}

// FromPresentation copies one of the teacher's presentations (D-76) into
// the room as a deck, ready to show.
func (s *Service) FromPresentation(ctx context.Context, userID, kind, id, presentationID string) (Deck, error) {
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return Deck{}, err
	}
	if !r.controller {
		return Deck{}, errNotTeacher
	}
	var title, file string
	var version, slides int
	err = s.pool.QueryRow(ctx, `SELECT p.title, coalesce(f.name, ''), p.version, coalesce(f.slides, 0)
		FROM presentation.presentations p LEFT JOIN presentation.files f ON f.presentation_id = p.id AND f.version = p.version
		WHERE p.id::text = $1 AND content.teaches_topic(p.topic_id, $2)`, presentationID, userID).Scan(&title, &file, &version, &slides)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deck{}, httpx.Invalid(map[string]string{"presentation_id": "one of your presentations"})
	}
	if err != nil {
		return Deck{}, err
	}
	if version == 0 || slides == 0 {
		return Deck{}, httpx.Invalid(map[string]string{"presentation_id": "that presentation has no slides yet"})
	}
	var did string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO deck.decks (kind, room_id, owner_id, title, file_name, slides, ready) VALUES ($1, $2, $3, $4, $5, $6, true) RETURNING id::text`,
			kind, id, userID, title, file, slides).Scan(&did); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO deck.slides (deck_id, n, image, text)
			SELECT $1, n, image, text FROM presentation.slides WHERE presentation_id::text = $2 AND version = $3`, did, presentationID, version); err != nil {
			return err
		}
		return audit.Log(ctx, tx, userID, "deck_from_presentation", "deck", did, map[string]string{"presentation_id": presentationID, "room": kind + ":" + id})
	})
	if err != nil {
		return Deck{}, err
	}
	return scanDeck(s.pool.QueryRow(ctx, `SELECT `+deckCols+deckFrom+` WHERE d.id = $1`, did), userID)
}

// Presentation is one the teacher can show.
type Presentation struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Topic  string `json:"topic"`
	Slides int    `json:"slides"`
}

// Presentations lists the teacher's presentations with slides: the room's
// classroom's, or all they teach when the room has none.
func (s *Service) Presentations(ctx context.Context, userID, kind, id string) ([]Presentation, error) {
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return nil, err
	}
	if !r.controller {
		return nil, errNotTeacher
	}
	classroom := ""
	if r.classroomID != nil {
		classroom = *r.classroomID
	}
	rows, err := s.pool.Query(ctx, `SELECT p.id::text, p.title, tp.name, f.slides
		FROM presentation.presentations p JOIN presentation.files f ON f.presentation_id = p.id AND f.version = p.version
		JOIN content.topics tp ON tp.id = p.topic_id JOIN content.modules m ON m.id = tp.module_id
		WHERE content.teaches(m.classroom_id, $1) AND ($2 = '' OR m.classroom_id::text = $2)
		ORDER BY p.updated_at DESC LIMIT 200`, userID, classroom)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Presentation, error) {
		var p Presentation
		return p, row.Scan(&p.ID, &p.Title, &p.Topic, &p.Slides)
	})
}

// deckIn finds a deck and its room as userID may see it.
func (s *Service) deckIn(ctx context.Context, userID, deckID string) (room, Deck, error) {
	if !isUUID(deckID) {
		return room{}, Deck{}, httpx.ErrNotFound
	}
	var kind, id string
	if err := s.pool.QueryRow(ctx, `SELECT kind, room_id::text FROM deck.decks WHERE id = $1`, deckID).Scan(&kind, &id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return room{}, Deck{}, httpx.ErrNotFound
		}
		return room{}, Deck{}, err
	}
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return r, Deck{}, err
	}
	d, err := scanDeck(s.pool.QueryRow(ctx, `SELECT `+deckCols+deckFrom+` WHERE d.id = $1`, deckID), userID)
	return r, d, err
}

// PutSlide stores one slide picture, a JPEG, for the deck's owner.
func (s *Service) PutSlide(ctx context.Context, userID, deckID string, n int, image []byte, text string) error {
	_, d, err := s.deckIn(ctx, userID, deckID)
	if err != nil {
		return err
	}
	if !d.Mine {
		return httpx.ErrNotFound
	}
	if n < 1 || n > d.Slides {
		return httpx.Invalid(map[string]string{"n": fmt.Sprintf("slide 1 to %d", d.Slides)})
	}
	if len(image) == 0 || len(image) > maxSlideBytes || !bytes.HasPrefix(image, []byte{0xFF, 0xD8, 0xFF}) {
		return httpx.Invalid(map[string]string{"image": "a JPEG picture of at most 1 MB"})
	}
	if rs := []rune(text); len(rs) > 5000 {
		text = string(rs[:5000])
	}
	var used int64
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(sum(length(sl.image)), 0) FROM deck.slides sl JOIN deck.decks d ON d.id = sl.deck_id
		JOIN deck.decks me ON me.id = $1 WHERE d.kind = me.kind AND d.room_id = me.room_id AND NOT (sl.deck_id = $1 AND sl.n = $2)`, deckID, n).Scan(&used); err != nil {
		return err
	}
	if used+int64(len(image)) > RoomStorageLimit {
		return httpx.NewError(http.StatusInsufficientStorage, "room_full", "this room's slides have used all their space; delete some first")
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO deck.slides (deck_id, n, image, text) VALUES ($1, $2, $3, $4)
		ON CONFLICT (deck_id, n) DO UPDATE SET image = $3, text = $4`, deckID, n, image, text)
	return err
}

// FinishDeck marks it ready once every slide is in.
func (s *Service) FinishDeck(ctx context.Context, userID, deckID string) (Deck, error) {
	_, d, err := s.deckIn(ctx, userID, deckID)
	if err != nil {
		return d, err
	}
	if !d.Mine {
		return d, httpx.ErrNotFound
	}
	var have int
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int FROM deck.slides WHERE deck_id = $1 AND n <= $2`, deckID, d.Slides).Scan(&have); err != nil {
		return d, err
	}
	if have != d.Slides {
		return d, httpx.Invalid(map[string]string{"slides": fmt.Sprintf("%d of %d slides are in", have, d.Slides)})
	}
	if _, err := s.pool.Exec(ctx, `UPDATE deck.decks SET ready = true WHERE id = $1`, deckID); err != nil {
		return d, err
	}
	d.Ready = true
	return d, nil
}

// DeleteDeck removes a deck: the teacher's to delete any, a student their own
// while it isn't on the screen.
func (s *Service) DeleteDeck(ctx context.Context, userID, deckID string) error {
	r, d, err := s.deckIn(ctx, userID, deckID)
	if err != nil {
		return err
	}
	if !r.controller && !d.Mine {
		return httpx.ErrNotFound
	}
	if !r.controller {
		var on bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deck.screens WHERE deck_id = $1)`, deckID).Scan(&on); err != nil {
			return err
		}
		if on {
			return httpx.Conflict("it's on the screen now; delete it afterwards")
		}
	}
	_, err = s.pool.Exec(ctx, `DELETE FROM deck.decks WHERE id = $1`, deckID)
	return err
}

// Slide is a slide picture: the teacher's of any deck, a student's of their
// own, anyone's of what's on the screen.
func (s *Service) Slide(ctx context.Context, userID, deckID string, n int) ([]byte, error) {
	r, d, err := s.deckIn(ctx, userID, deckID)
	if err != nil {
		return nil, err
	}
	if !r.controller && !d.Mine {
		var on bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deck.screens WHERE deck_id = $1)`, deckID).Scan(&on); err != nil {
			return nil, err
		}
		if !on {
			return nil, httpx.ErrNotFound
		}
	}
	var img []byte
	err = s.pool.QueryRow(ctx, `SELECT image FROM deck.slides WHERE deck_id = $1 AND n = $2`, deckID, n).Scan(&img)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	return img, err
}

// ShowInput puts a deck on the screen.
type ShowInput struct {
	DeckID string `json:"deck_id"`
	// Presenter: "" the teacher turns the slides; "owner" hands them to whoever uploaded it.
	Presenter string `json:"presenter"`
}

// Show puts a deck on the room's screen, for the teacher; handing a deck to
// the teacher that's already on keeps its slide (taking over).
func (s *Service) Show(ctx context.Context, userID, kind, id string, in ShowInput) (*Screen, error) {
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return nil, err
	}
	if !r.controller {
		return nil, errNotTeacher
	}
	var ready bool
	var owner *string
	err = s.pool.QueryRow(ctx, `SELECT ready, owner_id::text FROM deck.decks WHERE id::text = $1 AND kind = $2 AND room_id = $3`, in.DeckID, kind, id).Scan(&ready, &owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.Invalid(map[string]string{"deck_id": "slides in this room"})
	}
	if err != nil {
		return nil, err
	}
	if !ready {
		return nil, httpx.Conflict("its slides aren't all in yet")
	}
	var presenter any
	switch in.Presenter {
	case "":
	case "owner":
		if owner != nil && *owner != userID {
			presenter = *owner
		}
	default:
		return nil, httpx.Invalid(map[string]string{"presenter": `"" or "owner"`})
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO deck.screens (kind, room_id, deck_id, slide, presenter) VALUES ($1, $2, $3, 1, $4)
			ON CONFLICT (kind, room_id) DO UPDATE SET presenter = $4,
				slide = CASE WHEN deck.screens.deck_id = $3 THEN deck.screens.slide ELSE 1 END,
				started_at = CASE WHEN deck.screens.deck_id = $3 THEN deck.screens.started_at ELSE now() END,
				deck_id = $3`, kind, id, in.DeckID, presenter); err != nil {
			return err
		}
		return audit.Log(ctx, tx, userID, "deck_shown", "deck", in.DeckID, map[string]any{"room": kind + ":" + id, "presenter": presenter})
	})
	if err != nil {
		return nil, err
	}
	return s.screen(ctx, kind, id, userID)
}

// Stop takes the screen down: the teacher always, a presenter their own.
func (s *Service) Stop(ctx context.Context, userID, kind, id string) error {
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return err
	}
	q := `DELETE FROM deck.screens WHERE kind = $1 AND room_id = $2`
	args := []any{kind, id}
	if !r.controller {
		q += ` AND presenter = $3`
		args = append(args, userID)
	}
	tag, err := s.pool.Exec(ctx, q, args...)
	if err != nil {
		return err
	}
	if !r.controller && tag.RowsAffected() == 0 {
		return errNotPresenter
	}
	return nil
}

// Turn goes to slide n: the teacher always, otherwise only the presenter.
func (s *Service) Turn(ctx context.Context, userID, kind, id string, n int) (*Screen, error) {
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return nil, err
	}
	q := `UPDATE deck.screens sc SET slide = $3 FROM deck.decks d WHERE sc.kind = $1 AND sc.room_id = $2 AND d.id = sc.deck_id AND $3 BETWEEN 1 AND d.slides`
	args := []any{kind, id, n}
	if !r.controller {
		q += ` AND sc.presenter = $4`
		args = append(args, userID)
	}
	tag, err := s.pool.Exec(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		sc, err := s.screen(ctx, kind, id, userID)
		switch {
		case err != nil:
			return nil, err
		case sc != nil && !r.controller && !sc.Presenting:
			return nil, errNotPresenter
		}
		return nil, httpx.Invalid(map[string]string{"n": "no such slide, or nothing is on the screen"})
	}
	return s.screen(ctx, kind, id, userID)
}

// Convert turns PowerPoint into PDF through the room's teacher's Drive.
func (s *Service) Convert(ctx context.Context, userID, kind, id, name string, data []byte) ([]byte, error) {
	r, err := s.roomFor(ctx, userID, kind, id)
	if err != nil {
		return nil, err
	}
	if !r.controller && !r.studentDeck {
		return nil, errNoUploads
	}
	if s.convert == nil || r.teacherID == "" {
		return nil, httpx.NewError(http.StatusConflict, "no_drive", "PowerPoint can't be turned into slides here: save it as a PDF and upload that")
	}
	return s.convert(ctx, r.teacherID, name, data)
}
