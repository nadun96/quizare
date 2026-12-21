// Package tutor runs tutoring sessions (D-59): creating and joining them,
// the waiting room, starting and ending, what each student may publish,
// raised hands, chat and attendance. Media goes through LiveKit; this
// package decides who may do what and tells LiveKit (TS-NFR-22).
package tutor

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nadun96/quizplatform/tutoring/internal/authn"
	"github.com/nadun96/quizplatform/tutoring/internal/media"
	"github.com/nadun96/quizplatform/tutoring/internal/platform"
	"github.com/nadun96/quizplatform/tutoring/internal/web"
)

// Platform answers who may take part in a classroom, and finds teachers.
type Platform interface {
	Access(ctx context.Context, classroomID, userID string) (platform.Access, error)
	Teacher(ctx context.Context, email string) (platform.Person, error)
	Categories(ctx context.Context, classroomID, teacherID, setID string) ([]platform.Category, error)
	TopicClassroom(ctx context.Context, topicID string) (string, error)
	// Scheduling (D-84): someone's classrooms, and emails to a classroom's people.
	Classrooms(ctx context.Context, userID string) ([]platform.Classroom, error)
	Notify(ctx context.Context, n platform.Notice) error
}

// Media is the media server's part (LiveKit).
type Media interface {
	Token(g media.Grant) (string, error)
	SetPermission(ctx context.Context, room, identity string, subscribe bool, sources []string) error
	Mute(ctx context.Context, room, identity string, sources ...string) error
	MuteTrack(ctx context.Context, room, identity, sid string) error
	Remove(ctx context.Context, room, identity string) error
	EndRoom(ctx context.Context, room string) error
	Participants(ctx context.Context, room string) ([]media.Participant, error)
}

type Service struct {
	pool     *pgxpool.Pool
	platform Platform
	media    Media
	mediaURL string // what browsers connect to (wss://…)
	log      *slog.Logger
	now      func() time.Time
	hub      *hub
	rec      *recordings // nil: recording is off (D-80)
	origin   string      // the platform's address, for links in emails (D-84)
	// What each live session sends now, as the monitor last measured it (D-81).
	loadMu sync.Mutex
	load   map[string]Load
	// Quick reactions of the last minute, in memory only (TS-FR-26).
	reactMu sync.Mutex
	reacts  map[string]map[string]map[string]time.Time // session → person → kind → when
	mon     monitorState
}

func New(pool *pgxpool.Pool, p Platform, m Media, mediaURL string, log *slog.Logger) *Service {
	s := &Service{pool: pool, platform: p, media: m, mediaURL: mediaURL, log: log, now: time.Now, load: map[string]Load{}, reacts: map[string]map[string]map[string]time.Time{}, mon: monitorState{offered: map[string]bool{}}}
	s.hub = newHub(s)
	return s
}

// ---------- model ----------

type Session struct {
	ID            string     `json:"id"`
	TeacherID     string     `json:"teacher_id"`
	TeacherName   string     `json:"teacher_name"`
	ClassroomID   string     `json:"classroom_id"`
	ClassroomName string     `json:"classroom_name"`
	TopicID       *string    `json:"topic_id"`    // under this topic of the classroom (D-147)
	ArchivedAt    *time.Time `json:"archived_at"` // in the archive (D-149)
	Title         string     `json:"title"`
	JoinCode      string     `json:"join_code"`
	Status        string     `json:"status"` // open, live, ended
	AdmitMode     string     `json:"admit_mode"`
	Locked        bool       `json:"locked"`
	ChatMode      string     `json:"chat_mode"`
	SlowSeconds   int        `json:"slow_seconds"`
	PinnedID      *int64     `json:"pinned_id,omitempty"`
	// BroadcasterID is who broadcasts when it isn't the lead teacher
	// (TS-FR-17); BroadcastOffer is someone asked who hasn't answered.
	BroadcasterID  *string `json:"broadcaster_id,omitempty"`
	BroadcastOffer *string `json:"broadcast_offer,omitempty"`
	Layout         string  `json:"layout"` // spotlight, side or grid (TS-FR-13)
	// Breakout groups (D-79): open or not, the countdown before they close,
	// whether students pick their group, group chat, and what every student
	// may also do in groups (TS-FR-53).
	GroupsOpen    bool       `json:"groups_open"`
	GroupsCloseAt *time.Time `json:"groups_close_at,omitempty"`
	GroupsChoose  bool       `json:"groups_choose"`
	GroupChat     bool       `json:"group_chat"`
	GroupMic      bool       `json:"group_mic"`
	GroupCamera   bool       `json:"group_camera"`
	GroupScreen   bool       `json:"group_screen"`
	ScheduledAt   *time.Time `json:"scheduled_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	EndedAt       *time.Time `json:"ended_at,omitempty"`
	// The session's plan (TS-FR-08), and what the service switched off to
	// stay within the bandwidth budget until a teacher turns it back on
	// (TS-FR-38, TS-FR-39, D-81).
	Plan    Plan     `json:"plan"`
	AutoOff []string `json:"auto_off"`
	// Scheduling (D-84): the series it belongs to, how long it runs, the time
	// zone it was planned in, how early it opens for joining, the reminders
	// (minutes before), and when it was cancelled (status "cancelled").
	SeriesID     *string    `json:"series_id,omitempty"`
	DurationMin  int        `json:"duration_min"`
	TimeZone     string     `json:"time_zone"`
	OpenEarlyMin int        `json:"open_early_min"`
	Reminders    []int32    `json:"reminders"`
	CancelledAt  *time.Time `json:"cancelled_at,omitempty"`
	// The whiteboard (D-85): shown or not, who draws (teacher, everyone or
	// selected), the selected students (teachers only), and what was cleared.
	BoardOpen    bool     `json:"board_open"`
	BoardMode    string   `json:"board_mode"`
	BoardUsers   []string `json:"board_users,omitempty"`
	boardCleared int64
	// The poll running in the session (D-86): one of the teacher's platform polls.
	PollID    *string `json:"poll_id,omitempty"`
	PollCode  *string `json:"poll_code,omitempty"`
	PollTitle *string `json:"poll_title,omitempty"`
	// Look: cartoon or classic (D-169).
	Look string `json:"look"`
	// People is how many students came, and Recordings how many can still be
	// watched (D-199): in the teacher's list and a session's summary only.
	People     *int `json:"people,omitempty"`
	Recordings *int `json:"recordings,omitempty"`
}

// countCols are People and Recordings, after sessionCols.
const countCols = `, (SELECT count(DISTINCT v.user_id) FROM tutoring.visits v JOIN tutoring.participants pa ON pa.session_id = v.session_id AND pa.user_id = v.user_id
		WHERE v.session_id = sessions.id AND pa.role = 'student')::int,
	(SELECT count(*) FROM tutoring.recordings r WHERE r.session_id = sessions.id AND r.status = 'stopped')::int`

func scanCounted(row pgx.Row) (Session, error) {
	var people, recordings int
	s, err := scanSessionWith(row, &people, &recordings)
	s.People, s.Recordings = &people, &recordings
	return s, err
}

const sessionCols = `id, teacher_id, teacher_name, classroom_id, classroom_name, title, join_code, status, admit_mode, locked, chat_mode,
	slow_seconds, pinned_id, broadcaster_id, broadcast_offer, layout, groups_open, groups_close_at, groups_choose, group_chat,
	group_mic, group_camera, group_screen, scheduled_at, created_at, started_at, ended_at, plan, auto_off,
	series_id, duration_min, time_zone, open_early_min, reminders, cancelled_at,
	board_open, board_mode, board_users::text[], board_cleared, poll_id::text, poll_code, poll_title, topic_id::text, archived_at, look`

func scanSession(row pgx.Row) (Session, error) { return scanSessionWith(row) }

// scanSessionWith scans sessionCols and then any extra columns into extra.
func scanSessionWith(row pgx.Row, extra ...any) (Session, error) {
	var s Session
	var plan []byte
	dest := append([]any{&s.ID, &s.TeacherID, &s.TeacherName, &s.ClassroomID, &s.ClassroomName, &s.Title, &s.JoinCode, &s.Status, &s.AdmitMode,
		&s.Locked, &s.ChatMode, &s.SlowSeconds, &s.PinnedID, &s.BroadcasterID, &s.BroadcastOffer, &s.Layout,
		&s.GroupsOpen, &s.GroupsCloseAt, &s.GroupsChoose, &s.GroupChat, &s.GroupMic, &s.GroupCamera, &s.GroupScreen, &s.ScheduledAt, &s.CreatedAt, &s.StartedAt, &s.EndedAt,
		&plan, &s.AutoOff, &s.SeriesID, &s.DurationMin, &s.TimeZone, &s.OpenEarlyMin, &s.Reminders, &s.CancelledAt,
		&s.BoardOpen, &s.BoardMode, &s.BoardUsers, &s.boardCleared, &s.PollID, &s.PollCode, &s.PollTitle, &s.TopicID, &s.ArchivedAt, &s.Look}, extra...)
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, web.ErrNotFound
	}
	s.Plan = DefaultPlan
	if s.AutoOff == nil {
		s.AutoOff = []string{}
	}
	if s.Reminders == nil {
		s.Reminders = []int32{}
	}
	if err == nil && len(plan) > 2 {
		err = json.Unmarshal(plan, &s.Plan)
	}
	return s, err
}

// off says whether the service switched this off (D-81).
func (s Session) off(step string) bool { return slices.Contains(s.AutoOff, step) }

// Participant is one person in a session and what they may do.
type Participant struct {
	UserID      string     `json:"user_id"`
	Name        string     `json:"name"`
	Role        string     `json:"role"`  // teacher (the lead), coteacher or student
	State       string     `json:"state"` // waiting, admitted, refused, removed
	AllowMic    bool       `json:"allow_mic"`
	AllowCamera bool       `json:"allow_camera"`
	AllowScreen bool       `json:"allow_screen"`
	ChatMuted   bool       `json:"chat_muted"`
	HandAt      *time.Time `json:"hand_at,omitempty"`
	FirstAt     time.Time  `json:"first_at"`
	Online      bool       `json:"online"`
	Visiting    *int64     `json:"visiting,omitempty"` // a teacher visiting a group (D-79)
	Group       *int64     `json:"group,omitempty"`    // a student's breakout group (D-79)
}

const participantCols = `user_id, name, role, state, allow_mic, allow_camera, allow_screen, chat_muted, hand_at, first_at, visiting,
	(SELECT gm.group_id FROM tutoring.group_members gm WHERE gm.session_id = tutoring.participants.session_id AND gm.user_id = tutoring.participants.user_id)`

func scanParticipant(row pgx.Row) (Participant, error) {
	var p Participant
	err := row.Scan(&p.UserID, &p.Name, &p.Role, &p.State, &p.AllowMic, &p.AllowCamera, &p.AllowScreen, &p.ChatMuted, &p.HandAt, &p.FirstAt, &p.Visiting, &p.Group)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, web.ErrNotFound
	}
	return p, err
}

// Staff are the lead teacher and co-teachers.
func (p Participant) Staff() bool { return p.Role == "teacher" || p.Role == "coteacher" }

// allowed is what the teacher let a student share (TS-FR-20, TS-FR-21).
func (p Participant) allowed() []string {
	out := []string{}
	if p.AllowMic {
		out = append(out, media.Microphone)
	}
	if p.AllowCamera {
		out = append(out, media.Camera)
	}
	if p.AllowScreen {
		out = append(out, media.Screen, media.ScreenAudio)
	}
	return out
}

var (
	errEnded     = web.NewError(http.StatusGone, "session_ended", "this session has ended")
	errCancelled = web.NewError(http.StatusGone, "session_cancelled", "this session was cancelled")
	errLocked    = web.NewError(http.StatusForbidden, "session_locked", "this session is locked: nobody new can join")
	errRemoved   = web.NewError(http.StatusForbidden, "removed", "the teacher removed you from this session")
	errRefused   = web.NewError(http.StatusForbidden, "refused", "the teacher didn't admit you to this session")
	errNotLive   = web.NewError(http.StatusConflict, "not_live", "the session hasn't started yet")
	errLeadOnly  = web.NewError(http.StatusForbidden, "lead_only", "only the lead teacher can do this")
)

// ---------- sessions ----------

const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O or 1/I

func newCode() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b)
}

type CreateInput struct {
	ClassroomID string     `json:"classroom_id"`
	TopicID     string     `json:"topic_id"` // one of the classroom's topics; optional
	Title       string     `json:"title"`
	AdmitMode   string     `json:"admit_mode"`
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`
	Plan        *Plan      `json:"plan,omitempty"` // the lecture default when left out
	Look        string     `json:"look,omitempty"` // cartoon or classic; empty: the teacher's setting (D-169)
}

// topicIn checks a topic is in the classroom; nil for none.
func (s *Service) topicIn(ctx context.Context, classroomID, topicID string) (*string, error) {
	if topicID == "" {
		return nil, nil
	}
	in, err := s.platform.TopicClassroom(ctx, topicID)
	if errors.Is(err, web.ErrNotFound) || (err == nil && in != classroomID) {
		return nil, web.Invalid(map[string]string{"topic_id": "choose a topic in this classroom"})
	}
	if err != nil {
		return nil, err
	}
	return &topicID, nil
}

// Create makes a session for one of the teacher's classrooms (TS-FR-01).
func (s *Service) Create(ctx context.Context, p authn.Person, in CreateInput) (Session, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.AdmitMode == "" {
		in.AdmitMode = "auto"
	}
	f := map[string]string{}
	if n := len([]rune(in.Title)); n < 1 || n > 200 {
		f["title"] = "give the session a title of up to 200 characters"
	}
	if in.AdmitMode != "auto" && in.AdmitMode != "manual" {
		f["admit_mode"] = "admit automatically or manually"
	}
	if in.Look != "" && !validLook(in.Look) {
		f["look"] = "cartoon or classic"
	}
	if len(f) > 0 {
		return Session{}, web.Invalid(f)
	}
	plan := DefaultPlan
	if in.Plan != nil {
		b, err := s.budget(ctx)
		if err != nil {
			return Session{}, err
		}
		if err := in.Plan.clean(b); err != nil {
			return Session{}, err
		}
		plan = *in.Plan
	}
	planRaw, _ := json.Marshal(plan)
	a, err := s.platform.Access(ctx, in.ClassroomID, p.ID)
	if err != nil {
		return Session{}, err
	}
	if a.Role != "teacher" {
		return Session{}, web.NewError(http.StatusForbidden, "forbidden", "only the classroom's teacher can create its sessions")
	}
	if a.Archived {
		return Session{}, web.Conflict("this classroom is archived")
	}
	if a.Paused != "" {
		return Session{}, web.NewError(http.StatusConflict, "activities_paused", a.Paused)
	}
	topic, err := s.topicIn(ctx, a.ClassroomID, in.TopicID)
	if err != nil {
		return Session{}, err
	}
	for range 5 {
		sess, err := scanSession(s.pool.QueryRow(ctx, `INSERT INTO tutoring.sessions (teacher_id, teacher_name, classroom_id, classroom_name, title, join_code, admit_mode, scheduled_at, plan, topic_id, look)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING `+sessionCols, p.ID, p.Name, a.ClassroomID, a.ClassroomName, in.Title, newCode(), in.AdmitMode, in.ScheduledAt, planRaw, topic, lookOf(in.Look, a)))
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			continue // the join code was taken
		}
		return sess, err
	}
	return Session{}, errors.New("could not find a free join code")
}

// SessionSorts are the columns the teacher's list sorts by.
var sessionSorts = map[string]string{"created": "created_at", "title": "lower(title)", "scheduled": "scheduled_at"}

// SessionFilter narrows a teacher's sessions. To is the moment after the last day.
type SessionFilter struct {
	ClassroomID, TopicID, Status, View string
	From, To                           *time.Time
}

// List returns one page of a teacher's sessions (TS-FR-90, TS-FR-91).
func (s *Service) List(ctx context.Context, p authn.Person, f SessionFilter, pg Page) ([]Session, int, error) {
	where := ` FROM tutoring.sessions WHERE (teacher_id=$1 OR id IN (SELECT session_id FROM tutoring.coteachers WHERE user_id=$1))
		AND ($2 = '' OR classroom_id::text = $2) AND ($3 = '' OR status = $3) AND ($4 = '' OR title ILIKE $4) AND ($5 = '' OR topic_id::text = $5)
		AND CASE $6::text WHEN 'archived' THEN archived_at IS NOT NULL
			WHEN 'past' THEN archived_at IS NULL AND status IN ('ended', 'cancelled')
			ELSE archived_at IS NULL END
		AND ($7::timestamptz IS NULL OR coalesce(started_at, scheduled_at, created_at) >= $7)
		AND ($8::timestamptz IS NULL OR coalesce(started_at, scheduled_at, created_at) < $8)`
	args := []any{p.ID, f.ClassroomID, f.Status, pg.Like(), f.TopicID, f.View, f.From, f.To}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*)`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, _ := s.pool.Query(ctx, `SELECT `+sessionCols+countCols+where+pg.OrderBy(sessionSorts, "id")+pg.Limit(), args...)
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Session, error) { return scanCounted(r) })
	return list, total, err
}

// Summary is one of the caller's sessions with its counts, also long after it ended (D-199).
func (s *Service) Summary(ctx context.Context, p authn.Person, id string) (Session, error) {
	if _, err := s.readable(ctx, p, id); err != nil {
		return Session{}, err
	}
	return scanCounted(s.pool.QueryRow(ctx, `SELECT `+sessionCols+countCols+` FROM tutoring.sessions WHERE id=$1`, id))
}

// readable returns a session whose record the caller may read: they lead or
// co-teach it, whether or not they went in.
func (s *Service) readable(ctx context.Context, p authn.Person, id string) (Session, error) {
	sess, err := s.staffed(ctx, p, id)
	if !errors.Is(err, web.ErrNotFound) {
		return sess, err
	}
	var co bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tutoring.coteachers WHERE session_id::text=$1 AND user_id=$2)`, id, p.ID).Scan(&co); err != nil {
		return sess, err
	}
	if !co {
		return Session{}, web.ErrNotFound
	}
	return s.session(ctx, id)
}

func (s *Service) session(ctx context.Context, id string) (Session, error) {
	return scanSession(s.pool.QueryRow(ctx, `SELECT `+sessionCols+` FROM tutoring.sessions WHERE id=$1`, id))
}

// owned returns a session the caller leads: choosing the broadcaster,
// co-teachers, removing people and ending are the lead teacher's (TS-FR-71).
func (s *Service) owned(ctx context.Context, p authn.Person, id string) (Session, error) {
	sess, err := s.staffed(ctx, p, id)
	if err != nil {
		return sess, err
	}
	if sess.TeacherID != p.ID {
		return sess, errLeadOnly
	}
	return sess, nil
}

// staffed returns a session the caller leads or co-teaches: admitting,
// hands, permissions, mute and chat moderation are theirs too (TS-FR-71).
func (s *Service) staffed(ctx context.Context, p authn.Person, id string) (Session, error) {
	sess, err := s.session(ctx, id)
	if err != nil {
		return sess, err
	}
	if sess.TeacherID == p.ID {
		return sess, nil
	}
	if me, err := s.participant(ctx, id, p.ID); err == nil && me.Role == "coteacher" && me.State == "admitted" {
		return sess, nil
	}
	return sess, web.ErrNotFound // like other people's resources on the platform
}

func (s *Service) participant(ctx context.Context, sessionID, userID string) (Participant, error) {
	return scanParticipant(s.pool.QueryRow(ctx, `SELECT `+participantCols+` FROM tutoring.participants WHERE session_id=$1 AND user_id=$2`, sessionID, userID))
}

func (s *Service) logAction(ctx context.Context, sessionID, actorID, action string, target *string, details any) {
	b, _ := json.Marshal(details)
	if details == nil {
		b = []byte("{}")
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO tutoring.log (session_id, actor_id, action, target_id, details) VALUES ($1, $2, $3, $4, $5)`, sessionID, actorID, action, target, b); err != nil {
		s.log.Warn("tutoring log", "err", err)
	}
}

// ---------- joining (TS-FR-02, TS-FR-03) ----------

// View is a session as one person sees it.
type View struct {
	Session      Session       `json:"session"`
	Me           Participant   `json:"me"`
	Participants []Participant `json:"participants,omitempty"` // teachers and co-teachers only
	// Teachers are the lead teacher and co-teachers, so students know who
	// teaches (TS-FR-73).
	Teachers []Person `json:"teachers"`
	Online   int      `json:"online"`
	Waiting  int      `json:"waiting"`
	Pinned   *Message `json:"pinned,omitempty"`
	MediaURL string   `json:"media_url"`
	// Recording is shown to everyone while the presenter is recorded,
	// including students waiting to be let in (TS-FR-76, D-80).
	Recording *RecordingState `json:"recording,omitempty"`
	// Breakout groups (D-79): all of them for teachers; for students their
	// names and sizes, and who is in their own group.
	Groups     []Group  `json:"groups"`
	GroupMates []Person `json:"group_mates,omitempty"`
}

// Join enters a session by its code. The platform checks the classroom:
// its teacher, or an enrolled student (joining may enrol, BR-02). There
// are no guests (PO-11).
func (s *Service) Join(ctx context.Context, p authn.Person, code string) (View, error) {
	sess, err := scanSession(s.pool.QueryRow(ctx, `SELECT `+sessionCols+` FROM tutoring.sessions WHERE join_code=$1`, strings.ToUpper(strings.TrimSpace(code))))
	if err != nil {
		return View{}, err
	}
	if sess.Status == "ended" {
		return View{}, errEnded
	}
	if sess.Status == "cancelled" {
		return View{}, errCancelled
	}
	role := "student"
	var co bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tutoring.coteachers WHERE session_id=$1 AND user_id=$2)`, sess.ID, p.ID).Scan(&co); err != nil {
		return View{}, err
	}
	switch {
	case sess.TeacherID == p.ID:
		role = "teacher"
	case co: // the lead teacher chose them; no classroom check (TS-FR-70)
		role = "coteacher"
	default:
		a, err := s.platform.Access(ctx, sess.ClassroomID, p.ID)
		if err != nil {
			return View{}, err
		}
		if a.Role != "student" {
			return View{}, web.ErrForbidden
		}
		// A scheduled session opens for students a while before it starts (TS-FR-89).
		if err := s.notYetOpen(sess); err != nil {
			return View{}, err
		}
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		existing, err := scanParticipant(tx.QueryRow(ctx, `SELECT `+participantCols+` FROM tutoring.participants WHERE session_id=$1 AND user_id=$2 FOR UPDATE`, sess.ID, p.ID))
		switch {
		case err == nil:
			switch existing.State {
			case "removed":
				return errRemoved
			case "refused":
				return errRefused
			}
			_, err = tx.Exec(ctx, `UPDATE tutoring.participants SET name=$3 WHERE session_id=$1 AND user_id=$2`, sess.ID, p.ID, p.Name)
			return err
		case !errors.Is(err, web.ErrNotFound):
			return err
		}
		if sess.Locked && role == "student" {
			return errLocked
		}
		state := "admitted"
		if role == "student" && sess.AdmitMode == "manual" {
			state = "waiting"
		}
		_, err = tx.Exec(ctx, `INSERT INTO tutoring.participants (session_id, user_id, name, role, state, first_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			sess.ID, p.ID, p.Name, role, state, s.now())
		return err
	})
	if err != nil {
		return View{}, err
	}
	s.hub.changed(sess.ID)
	return s.View(ctx, p, sess.ID)
}

// View returns the session as p sees it.
func (s *Service) View(ctx context.Context, p authn.Person, sessionID string) (View, error) {
	sn, err := s.snapshot(ctx, sessionID)
	if err != nil {
		return View{}, err
	}
	v, ok := sn.viewFor(p.ID, s.mediaURL)
	if !ok {
		return View{}, web.ErrNotFound
	}
	return v, nil
}

// MediaTokens are the tokens one person joins the media rooms with.
type MediaTokens struct {
	URL   string `json:"url"`
	Main  string `json:"main"`            // the broadcast everyone watches
	Stage string `json:"stage,omitempty"` // backstage: students' tracks, for teachers only
	// Group is the breakout group's room (D-79): a student's own group, or
	// the one a teacher is visiting. Its members see and hear each other.
	Group     string `json:"group,omitempty"`
	GroupRoom string `json:"group_room,omitempty"`
}

// MediaToken lets an admitted person join the session's media rooms, with
// exactly the sources they may publish in each and what they may watch
// (TS-NFR-21, TS-NFR-22). Teachers can join before the start to check their
// devices; students once it is live.
func (s *Service) MediaToken(ctx context.Context, p authn.Person, sessionID string) (MediaTokens, error) {
	sess, err := s.session(ctx, sessionID)
	if err != nil {
		return MediaTokens{}, err
	}
	me, err := s.participant(ctx, sessionID, p.ID)
	if err != nil {
		return MediaTokens{}, err
	}
	switch {
	case sess.Status == "ended":
		return MediaTokens{}, errEnded
	case me.State != "admitted":
		return MediaTokens{}, web.NewError(http.StatusForbidden, "not_admitted", "you haven't been admitted yet")
	case me.Role == "student" && sess.Status != "live":
		return MediaTokens{}, errNotLive
	}
	meta, _ := json.Marshal(map[string]string{"role": me.Role})
	out := MediaTokens{URL: s.mediaURL}
	if out.Main, err = s.media.Token(media.Grant{Room: sess.ID, Identity: p.ID, Name: me.Name, Metadata: string(meta), Subscribe: true, Sources: mainSources(sess, me)}); err != nil {
		return out, err
	}
	if stage := stageSources(sess, me); me.Staff() || len(stage) > 0 {
		if out.Stage, err = s.media.Token(media.Grant{Room: stageRoom(sess.ID), Identity: p.ID, Name: me.Name, Metadata: string(meta), Subscribe: me.Staff(), Sources: stage}); err != nil {
			return out, err
		}
	}
	if room := groupRoomOf(sess, me); room != "" {
		out.GroupRoom = room
		out.Group, err = s.media.Token(media.Grant{Room: room, Identity: p.ID, Name: me.Name, Metadata: string(meta), Subscribe: true, Sources: groupSources(sess, me)})
	}
	return out, err
}

// ---------- the teacher's controls ----------

// Start makes the session live (TS-FR-04), when its plan fits what the
// server has free (TS-FR-32). Force starts it over the budget, up to the
// hard limit, which nothing goes above.
func (s *Service) Start(ctx context.Context, p authn.Person, id string, force bool) error {
	sess, err := s.owned(ctx, p, id)
	if err != nil {
		return err
	}
	if sess.Status != "open" {
		return web.Conflict("the session has already started or ended")
	}
	// The admin may have paused new activities since it was made (D-90).
	if a, err := s.platform.Access(ctx, sess.ClassroomID, p.ID); err != nil {
		return err
	} else if a.Paused != "" {
		return web.NewError(http.StatusConflict, "activities_paused", a.Paused)
	}
	pv, err := s.planView(ctx, sess, sess.Plan)
	if err != nil {
		return err
	}
	switch {
	case pv.Forecast.Mbps > pv.HardFree:
		return overBudget(fmt.Sprintf("its plan needs about %.0f Mbit/s and the server can give at most %.0f", pv.Forecast.Mbps, pv.HardFree), advise(sess.Plan, pv.HardFree)...)
	case !pv.Fits && !force:
		return overBudget(fmt.Sprintf("its plan needs about %.0f Mbit/s and %.0f are free", pv.Forecast.Mbps, pv.Limit), append(pv.Advice, "start anyway")...)
	case !pv.Fits:
		s.logAction(ctx, id, p.ID, "budget_overridden", nil, map[string]any{"start": pv.Forecast.Mbps})
	}
	if _, err := s.pool.Exec(ctx, `UPDATE tutoring.sessions SET status='live', started_at=$2 WHERE id=$1`, id, s.now()); err != nil {
		return err
	}
	s.hub.startVisits(ctx, id)
	s.hub.changed(id)
	return nil
}

// End stops the session: everyone is disconnected and no media is sent
// any more (TS-FR-04).
func (s *Service) End(ctx context.Context, p authn.Person, id string) error {
	sess, err := s.owned(ctx, p, id)
	if err != nil {
		return err
	}
	return s.endSession(ctx, sess)
}

// endSession ends a session for everyone: its teacher's End, or the admin's (D-90).
func (s *Service) endSession(ctx context.Context, sess Session) error {
	id := sess.ID
	if sess.Status == "ended" {
		return nil
	}
	now := s.now()
	if _, err := s.pool.Exec(ctx, `UPDATE tutoring.sessions SET status='ended', ended_at=$2 WHERE id=$1`, id, now); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE tutoring.visits SET left_at=$2 WHERE session_id=$1 AND left_at IS NULL`, id, now); err != nil {
		return err
	}
	gs, err := s.groups(ctx, s.pool, id)
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE tutoring.sessions SET groups_open=false, groups_close_at=NULL WHERE id=$1`, id); err != nil {
		return err
	}
	// Browsers hear first, so they leave the media rooms themselves; then the
	// rooms go, which stops anything still being sent.
	s.hub.end(id)
	s.endGroupRooms(ctx, id, gs)
	for _, room := range []string{id, stageRoom(id)} {
		if err := s.media.EndRoom(ctx, room); err != nil && !errors.Is(err, media.ErrNotInRoom) {
			s.log.Warn("ending media room", "session", id, "room", room, "err", err)
		}
	}
	return nil
}

type SettingsInput struct {
	Layout      *string `json:"layout,omitempty"`
	Locked      *bool   `json:"locked,omitempty"`
	AdmitMode   *string `json:"admit_mode,omitempty"`
	ChatMode    *string `json:"chat_mode,omitempty"`
	SlowSeconds *int    `json:"slow_seconds,omitempty"`
	Look        *string `json:"look,omitempty"` // cartoon or classic (D-169)
}

var chatModes = map[string]bool{"off": true, "to_teacher": true, "everyone": true, "announcements": true}

// Settings changes the lock (TS-FR-61), admission and chat (TS-FR-40, TS-FR-42); it applies at once.
func (s *Service) Settings(ctx context.Context, p authn.Person, id string, in SettingsInput) error {
	// Co-teachers moderate the chat; the lock, admission and layout are the lead's.
	get := s.staffed
	if in.Locked != nil || in.AdmitMode != nil || in.Layout != nil || in.Look != nil {
		get = s.owned
	}
	sess, err := get(ctx, p, id)
	if err != nil {
		return err
	}
	f := map[string]string{}
	if in.Layout != nil && *in.Layout != "spotlight" && *in.Layout != "side" && *in.Layout != "grid" {
		f["layout"] = "spotlight, side or grid"
	}
	if in.AdmitMode != nil && *in.AdmitMode != "auto" && *in.AdmitMode != "manual" {
		f["admit_mode"] = "admit automatically or manually"
	}
	if in.ChatMode != nil && !chatModes[*in.ChatMode] {
		f["chat_mode"] = "off, to_teacher, everyone or announcements"
	}
	if in.SlowSeconds != nil && (*in.SlowSeconds < 0 || *in.SlowSeconds > 600) {
		f["slow_seconds"] = "0 to 600 seconds"
	}
	if in.Look != nil && !validLook(*in.Look) {
		f["look"] = "cartoon or classic"
	}
	if len(f) > 0 {
		return web.Invalid(f)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE tutoring.sessions SET locked=coalesce($2, locked), admit_mode=coalesce($3, admit_mode),
		chat_mode=coalesce($4, chat_mode), slow_seconds=coalesce($5, slow_seconds), layout=coalesce($6, layout), look=coalesce($7, look) WHERE id=$1`,
		sess.ID, in.Locked, in.AdmitMode, in.ChatMode, in.SlowSeconds, in.Layout, in.Look); err != nil {
		return err
	}
	s.logAction(ctx, id, p.ID, "settings_changed", nil, in)
	s.hub.changed(id)
	return nil
}

// Admit lets waiting students in, or refuses them (TS-FR-03).
func (s *Service) Admit(ctx context.Context, p authn.Person, id string, userIDs []string, admit bool) (int, error) {
	if _, err := s.staffed(ctx, p, id); err != nil {
		return 0, err
	}
	state := "admitted"
	if !admit {
		state = "refused"
	}
	tag, err := s.pool.Exec(ctx, `UPDATE tutoring.participants SET state=$3 WHERE session_id=$1 AND user_id = ANY($2::uuid[]) AND state='waiting'`, id, userIDs, state)
	if err != nil {
		return 0, err
	}
	if !admit {
		for _, u := range userIDs {
			s.hub.kick(id, u, "refused")
		}
	}
	s.hub.changed(id)
	return int(tag.RowsAffected()), nil
}

// Remove takes a student out; they can't rejoin this session (TS-FR-60).
func (s *Service) Remove(ctx context.Context, p authn.Person, id, userID string) error {
	if _, err := s.owned(ctx, p, id); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE tutoring.participants SET state='removed', hand_at=NULL WHERE session_id=$1 AND user_id=$2 AND role='student'`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return web.ErrNotFound
	}
	for _, room := range []string{id, stageRoom(id)} {
		if err := s.media.Remove(ctx, room, userID); err != nil && !errors.Is(err, media.ErrNotInRoom) {
			return err
		}
	}
	if _, err := s.pool.Exec(ctx, `UPDATE tutoring.sessions SET broadcaster_id = NULLIF(broadcaster_id, $2), broadcast_offer = NULLIF(broadcast_offer, $2) WHERE id=$1`, id, userID); err != nil {
		return err
	}
	s.logAction(ctx, id, p.ID, "removed", &userID, nil)
	s.hub.kick(id, userID, "removed")
	s.hub.changed(id)
	return nil
}

// PermissionsInput allows or forbids devices (nil leaves one as it is),
// for some students or for everyone, and optionally asks them to turn the
// allowed devices on (TS-FR-21, TS-FR-22, TS-FR-24).
type PermissionsInput struct {
	UserIDs []string `json:"user_ids,omitempty"`
	All     bool     `json:"all,omitempty"`
	Mic     *bool    `json:"mic,omitempty"`
	Camera  *bool    `json:"camera,omitempty"`
	Screen  *bool    `json:"screen,omitempty"`
	Ask     bool     `json:"ask,omitempty"`
	// LowerHand clears the students' raised hands, as allowing from the queue does.
	LowerHand bool `json:"lower_hand,omitempty"`
}

func (s *Service) SetPermissions(ctx context.Context, p authn.Person, id string, in PermissionsInput) (int, error) {
	sess, err := s.staffed(ctx, p, id)
	if err != nil {
		return 0, err
	}
	if !in.All && len(in.UserIDs) == 0 {
		return 0, web.Invalid(map[string]string{"user_ids": "choose students, or everyone"})
	}
	if err := s.checkStudentShares(ctx, sess, in); err != nil {
		return 0, err
	}
	rows, _ := s.pool.Query(ctx, `UPDATE tutoring.participants SET allow_mic=coalesce($3, allow_mic), allow_camera=coalesce($4, allow_camera),
		allow_screen=coalesce($5, allow_screen), hand_at=CASE WHEN $6 THEN NULL ELSE hand_at END
		WHERE session_id=$1 AND role='student' AND state IN ('admitted', 'waiting') AND ($7 OR user_id = ANY($2::uuid[]))
		RETURNING `+participantCols, id, in.UserIDs, in.Mic, in.Camera, in.Screen, in.LowerHand, in.All)
	changed, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Participant, error) { return scanParticipant(r) })
	if err != nil {
		return 0, err
	}
	for _, c := range changed {
		// Live at once for anyone connected; the next token carries it otherwise.
		s.applyMedia(ctx, sess, c)
		if in.Ask {
			s.hub.send(id, c.UserID, event{Type: "ask", Data: map[string]bool{"mic": in.Mic != nil && *in.Mic, "camera": in.Camera != nil && *in.Camera, "screen": in.Screen != nil && *in.Screen}})
		}
	}
	s.logAction(ctx, id, p.ID, "permissions_changed", nil, in)
	s.hub.changed(id)
	return len(changed), nil
}

// MuteInput mutes or stops published devices, for one student or everyone (TS-FR-23).
type MuteInput struct {
	UserID string `json:"user_id,omitempty"`
	All    bool   `json:"all,omitempty"`
	Mic    bool   `json:"mic,omitempty"`
	Camera bool   `json:"camera,omitempty"`
	Screen bool   `json:"screen,omitempty"`
}

func (s *Service) Mute(ctx context.Context, p authn.Person, id string, in MuteInput) error {
	if _, err := s.staffed(ctx, p, id); err != nil {
		return err
	}
	var sources []string
	if in.Mic {
		sources = append(sources, media.Microphone)
	}
	if in.Camera {
		sources = append(sources, media.Camera)
	}
	if in.Screen {
		sources = append(sources, media.Screen, media.ScreenAudio)
	}
	if len(sources) == 0 {
		return web.Invalid(map[string]string{"mic": "choose what to mute"})
	}
	var targets []string
	if in.All {
		rows, _ := s.pool.Query(ctx, `SELECT user_id FROM tutoring.participants WHERE session_id=$1 AND role='student' AND state='admitted'`, id)
		var err error
		if targets, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
			return err
		}
	} else {
		if _, err := s.participant(ctx, id, in.UserID); err != nil {
			return err
		}
		targets = []string{in.UserID}
	}
	for _, u := range targets {
		for _, room := range []string{id, stageRoom(id)} {
			if err := s.media.Mute(ctx, room, u, sources...); err != nil && !errors.Is(err, media.ErrNotInRoom) {
				return err
			}
		}
	}
	s.logAction(ctx, id, p.ID, "muted", nil, in)
	return nil
}

// Hand raises or lowers the caller's own hand (TS-FR-24).
func (s *Service) Hand(ctx context.Context, p authn.Person, id string, raised bool) error {
	me, err := s.participant(ctx, id, p.ID)
	if err != nil {
		return err
	}
	if me.Role != "student" || me.State != "admitted" {
		return web.ErrForbidden
	}
	var at *time.Time
	if raised {
		if me.HandAt != nil {
			return nil // keeps its place in the queue
		}
		now := s.now()
		at = &now
	}
	if _, err := s.pool.Exec(ctx, `UPDATE tutoring.participants SET hand_at=$3 WHERE session_id=$1 AND user_id=$2`, id, p.ID, at); err != nil {
		return err
	}
	s.hub.changed(id)
	return nil
}

// LowerHand lowers a student's hand for them.
func (s *Service) LowerHand(ctx context.Context, p authn.Person, id, userID string) error {
	if _, err := s.staffed(ctx, p, id); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE tutoring.participants SET hand_at=NULL WHERE session_id=$1 AND user_id=$2`, id, userID); err != nil {
		return err
	}
	s.hub.changed(id)
	return nil
}

// CloseOpenVisits ends visits left open by a restart; people reconnect and
// open new ones (TS-NFR-11).
func (s *Service) CloseOpenVisits(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE tutoring.visits SET left_at=$1 WHERE left_at IS NULL`, s.now())
	return err
}

func validLook(l string) bool { return l == "cartoon" || l == "classic" }

// lookOf is a new session's look: as asked, else the teacher's setting on
// the platform, else classic (D-169).
func lookOf(asked string, a platform.Access) string {
	switch {
	case validLook(asked):
		return asked
	case validLook(a.Look):
		return a.Look
	}
	return "classic"
}
