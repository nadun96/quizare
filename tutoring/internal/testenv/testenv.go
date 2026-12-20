// Package testenv runs the tutoring service against a real PostgreSQL, a
// fake platform and a fake LiveKit, for API tests.
//
// It uses QP_TEST_DATABASE_URL when set (as the platform's tests do, e.g.
// `go run ./cmd/testdb` in backend/), and otherwise starts an embedded
// PostgreSQL for the run.
package testenv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	embeddedpostgres "github.com/fergusstrange/embedded-postgres"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nadun96/quizplatform/tutoring/internal/authn"
	"github.com/nadun96/quizplatform/tutoring/internal/db"
	"github.com/nadun96/quizplatform/tutoring/internal/media"
	"github.com/nadun96/quizplatform/tutoring/internal/platform"
	"github.com/nadun96/quizplatform/tutoring/internal/tutor"
	"github.com/nadun96/quizplatform/tutoring/migrations"
)

var (
	once     sync.Once
	baseURL  string
	setupErr error
	stop     func()
	counter  atomic.Int64
)

// Main stops the embedded database after the run: func TestMain(m *testing.M) { testenv.Main(m) }.
func Main(m *testing.M) {
	code := m.Run()
	if stop != nil {
		stop()
	}
	os.Exit(code)
}

func setup() {
	if u := os.Getenv("QP_TEST_DATABASE_URL"); u != "" {
		baseURL = u
		return
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		setupErr = err
		return
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	cache, _ := os.UserCacheDir()
	rt, err := os.MkdirTemp("", "tutor-pg-")
	if err != nil {
		setupErr = err
		return
	}
	pg := embeddedpostgres.NewDatabase(embeddedpostgres.DefaultConfig().Version(embeddedpostgres.V16).Port(uint32(port)).
		CachePath(filepath.Join(cache, "quizplatform-pg")).RuntimePath(rt).Logger(io.Discard).
		StartParameters(map[string]string{"fsync": "off", "max_connections": "200"}))
	if err := pg.Start(); err != nil {
		setupErr = err
		return
	}
	stop = func() { _ = pg.Stop(); _ = os.RemoveAll(rt) }
	baseURL = fmt.Sprintf("postgres://postgres:postgres@localhost:%d/postgres?sslmode=disable", port)
}

func newDB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	once.Do(setup)
	if setupErr != nil {
		t.Fatalf("test database: %v", setupErr)
	}
	ctx := context.Background()
	name := fmt.Sprintf("tutor_test_%d_%d", os.Getpid(), counter.Add(1))
	conn, err := pgx.Connect(ctx, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	conn.Close(ctx)
	u, _ := url.Parse(baseURL)
	u.Path = "/" + name
	pool, err := db.Open(ctx, u.String(), 8, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if c, err := pgx.Connect(ctx, baseURL); err == nil {
			_, _ = c.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
			c.Close(ctx)
		}
	})
	return pool
}

// Secret is the key the fake platform and the service share.
var Secret = bytes.Repeat([]byte{5}, 32)

// Platform is a fake of the platform's internal API: classrooms with their
// teacher and enrolled students.
type Platform struct {
	mu       sync.Mutex
	Teachers map[string]string          // classroom → teacher
	Topics   map[string]string          // topic → classroom
	Enrolled map[string]map[string]bool // classroom → students
	Archived map[string]bool
	Paused   map[string]string          // teacher → why the admin paused new activities (D-90)
	Looks    map[string]string          // teacher → how their new sessions look (D-169)
	Accounts map[string]platform.Person // teacher accounts by email
	// Categories of each classroom, with their students (D-79).
	Categories map[string][]platform.Category
	Calls      int
	BadTokens  int
	// Notices are the emails tutoring asked for (D-84).
	Notices []platform.Notice
}

// TakeNotices returns and forgets the notices so far.
func (p *Platform) TakeNotices() []platform.Notice {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.Notices
	p.Notices = nil
	return out
}

func (p *Platform) Enrol(classroom, student string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Enrolled[classroom] == nil {
		p.Enrolled[classroom] = map[string]bool{}
	}
	p.Enrolled[classroom][student] = true
}

func (p *Platform) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Calls++
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if _, err := jwt.Parse(raw, func(*jwt.Token) (any, error) { return Secret, nil }, jwt.WithIssuer("tutoring"), jwt.WithAudience("quiz-platform"),
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired()); err != nil ||
		(r.URL.Path != "/internal/tutoring/access" && r.URL.Path != "/internal/tutoring/topic" && r.URL.Path != "/internal/tutoring/teacher" && r.URL.Path != "/internal/tutoring/categories" &&
			r.URL.Path != "/internal/tutoring/classrooms" && r.URL.Path != "/internal/tutoring/notify") {
		p.BadTokens++
		w.WriteHeader(404)
		return
	}
	switch r.URL.Path {
	case "/internal/tutoring/classrooms":
		var in struct {
			UserID string `json:"user_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		out := []platform.Classroom{}
		for c, t := range p.Teachers {
			switch {
			case t == in.UserID:
				out = append(out, platform.Classroom{ID: c, Name: "Room " + c[:4], Role: "teacher"})
			case p.Enrolled[c][in.UserID]:
				out = append(out, platform.Classroom{ID: c, Name: "Room " + c[:4], Role: "student"})
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"classrooms": out})
		return
	case "/internal/tutoring/notify":
		var n platform.Notice
		_ = json.NewDecoder(r.Body).Decode(&n)
		if _, ok := p.Teachers[n.ClassroomID]; !ok {
			w.WriteHeader(404)
			return
		}
		p.Notices = append(p.Notices, n)
		_ = json.NewEncoder(w).Encode(map[string]int{"sent": 1})
		return
	}
	if r.URL.Path == "/internal/tutoring/topic" {
		var in struct {
			TopicID string `json:"topic_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		c, ok := p.Topics[in.TopicID]
		if !ok {
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"classroom_id": c})
		return
	}
	if r.URL.Path == "/internal/tutoring/categories" {
		var in struct {
			ClassroomID string `json:"classroom_id"`
			TeacherID   string `json:"teacher_id"`
			SetID       string `json:"set_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if p.Teachers[in.ClassroomID] != in.TeacherID {
			w.WriteHeader(404)
			return
		}
		cats := p.Categories[in.ClassroomID+in.SetID]
		if cats == nil {
			cats = []platform.Category{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"categories": cats})
		return
	}
	if r.URL.Path == "/internal/tutoring/teacher" {
		var in struct {
			Email string `json:"email"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		t, ok := p.Accounts[strings.ToLower(in.Email)]
		if !ok {
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(t)
		return
	}
	var in struct{ ClassroomID, UserID string }
	_ = json.NewDecoder(r.Body).Decode(&struct {
		ClassroomID *string `json:"classroom_id"`
		UserID      *string `json:"user_id"`
	}{&in.ClassroomID, &in.UserID})
	teacher, ok := p.Teachers[in.ClassroomID]
	w.Header().Set("Content-Type", "application/json")
	switch {
	case !ok:
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"code":"not_found","message":"resource not found"}`))
	case teacher == in.UserID:
		_ = json.NewEncoder(w).Encode(platform.Access{ClassroomID: in.ClassroomID, ClassroomName: "Room " + in.ClassroomID[:4], TeacherID: teacher, Archived: p.Archived[in.ClassroomID], Role: "teacher", Paused: p.Paused[teacher], Look: p.Looks[teacher]})
	case p.Enrolled[in.ClassroomID][in.UserID]:
		_ = json.NewEncoder(w).Encode(platform.Access{ClassroomID: in.ClassroomID, ClassroomName: "Room " + in.ClassroomID[:4], TeacherID: teacher, Role: "student"})
	default:
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"code":"not_enrolled","message":"you are not enrolled in this classroom"}`))
	}
}

// Call is one request the fake LiveKit received.
type Call struct {
	Method string
	Body   map[string]any
}

// LiveKit is a fake of LiveKit's server API (Twirp JSON).
type LiveKit struct {
	mu     sync.Mutex
	calls  []Call
	Tracks map[string][]media.Track // identity → published tracks, in any room without its own
	// rooms are the tracks of particular rooms (D-81): room → identity → tracks.
	rooms map[string]map[string][]media.Track
}

// Publish sets what identity publishes in one room.
func (l *LiveKit) Publish(room, identity string, tracks ...media.Track) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rooms == nil {
		l.rooms = map[string]map[string][]media.Track{}
	}
	if l.rooms[room] == nil {
		l.rooms[room] = map[string][]media.Track{}
	}
	l.rooms[room][identity] = tracks
}

// Published is what identity publishes in a room now.
func (l *LiveKit) Published(room, identity string) []media.Track {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.rooms[room][identity])
}

func (l *LiveKit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	method := strings.TrimPrefix(r.URL.Path, "/twirp/livekit.RoomService/")
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	room, _ := body["room"].(string)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, Call{method, body})
	tracks := l.Tracks
	if rt, ok := l.rooms[room]; ok {
		tracks = rt
	}
	w.Header().Set("Content-Type", "application/json")
	switch method {
	case "ListParticipants":
		ps := []media.Participant{}
		for id, ts := range tracks {
			ps = append(ps, media.Participant{Identity: id, Tracks: ts})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"participants": ps})
		return
	case "MutePublishedTrack":
		if rt, ok := l.rooms[room]; ok {
			who, _ := body["identity"].(string)
			for i, t := range rt[who] {
				if t.Sid == body["trackSid"] {
					rt[who][i].Muted = true
				}
			}
		}
	}
	_, _ = w.Write([]byte(`{}`))
}

// Calls returns and forgets the calls of one method.
func (l *LiveKit) Calls(method string) []Call {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out, rest []Call
	for _, c := range l.calls {
		if c.Method == method {
			out = append(out, c)
		} else {
			rest = append(rest, c)
		}
	}
	l.calls = rest
	return out
}

// Metrics is a fake of LiveKit's Prometheus endpoint (D-82): counters a test moves on.
type Metrics struct {
	mu                         sync.Mutex
	BytesIn, BytesOut, CPUSecs float64
	Down                       bool // answers 503
}

// Add moves the counters on.
func (m *Metrics) Add(in, out, cpu float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.BytesIn += in
	m.BytesOut += out
	m.CPUSecs += cpu
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintf(w, "# TYPE livekit_packet_bytes counter\nlivekit_packet_bytes{direction=\"incoming\",transmission=\"initial\"} %g\nlivekit_packet_bytes{direction=\"outgoing\",transmission=\"initial\"} %g\nprocess_cpu_seconds_total %g\n",
		m.BytesIn, m.BytesOut, m.CPUSecs)
}

type Env struct {
	// Metrics is LiveKit's Prometheus endpoint, as the monitor reads it (D-82).
	Metrics  *Metrics
	T        testing.TB
	Pool     *pgxpool.Pool
	Service  *tutor.Service
	Server   *httptest.Server
	Platform *Platform
	LiveKit  *LiveKit
	Origin   string
	LKSecret []byte
	// RecordingsDir holds the recordings (D-80).
	RecordingsDir string
	seq           atomic.Int64
}

// New starts the service with fakes around it.
func New(t testing.TB) *Env {
	t.Helper()
	e := &Env{T: t, Pool: newDB(t), Platform: &Platform{Teachers: map[string]string{}, Enrolled: map[string]map[string]bool{}, Archived: map[string]bool{}, Paused: map[string]string{}, Looks: map[string]string{}, Accounts: map[string]platform.Person{},
		Categories: map[string][]platform.Category{}},
		LiveKit: &LiveKit{Tracks: map[string][]media.Track{}}, Origin: "https://quiz.example.edu", LKSecret: []byte("livekit-secret-of-at-least-32-chars!!")}
	plat := httptest.NewServer(e.Platform)
	lk := httptest.NewServer(e.LiveKit)
	t.Cleanup(plat.Close)
	t.Cleanup(lk.Close)
	keys := authn.Keys{Secret: Secret}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.Service = tutor.New(e.Pool, platform.New(plat.URL, keys), media.New(lk.URL, "devkey", e.LKSecret), "wss://tutor.example.edu", log)
	e.Metrics = &Metrics{}
	met := httptest.NewServer(e.Metrics)
	t.Cleanup(met.Close)
	e.Service.SetMetrics(met.URL + "/metrics")
	e.Service.SetLinks(e.Origin)
	e.RecordingsDir = t.TempDir()
	if err := e.Service.SetRecordings(e.RecordingsDir, Secret); err != nil {
		t.Fatal(err)
	}
	e.Server = httptest.NewServer(e.Service.Handler(keys, e.Origin, e.Pool))
	t.Cleanup(e.Server.Close)
	return e
}

// Person is someone with a platform token.
type Person struct {
	e     *Env
	ID    string
	Name  string
	Role  string
	Email string
}

func uuid(n int64, kind byte) string {
	return fmt.Sprintf("%08x-0000-4000-8%03x-%012x", n, kind, n)
}

// NewPerson makes someone the platform would vouch for. Teachers can be
// found by their email (Email).
func (e *Env) NewPerson(role, name string) *Person {
	n := e.seq.Add(1)
	p := &Person{e: e, ID: uuid(n, 1), Name: name, Role: role, Email: fmt.Sprintf("%s%d@example.edu", role, n)}
	if role == "teacher" {
		e.Platform.mu.Lock()
		e.Platform.Accounts[p.Email] = platform.Person{ID: p.ID, Name: name}
		e.Platform.mu.Unlock()
	}
	return p
}

// NewClassroom makes a classroom taught by teacher.
func (e *Env) NewClassroom(teacher *Person) string {
	id := uuid(e.seq.Add(1), 2)
	e.Platform.mu.Lock()
	e.Platform.Teachers[id] = teacher.ID
	e.Platform.mu.Unlock()
	return id
}

// Token is the platform's 5-minute token for p.
func (p *Person) Token() string {
	now := time.Now()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"iss": "quiz-platform", "aud": "tutoring", "sub": p.ID, "name": p.Name, "role": p.Role,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()}).SignedString(Secret)
	if err != nil {
		p.e.T.Fatal(err)
	}
	return s
}

// Do sends a request as p and returns the status and body.
func (p *Person) Do(method, path string, body any) (int, []byte) {
	p.e.T.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, p.e.Server.URL+path, r)
	req.Header.Set("Authorization", "Bearer "+p.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		p.e.T.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

// Call is Do, failing the test unless the status is want, decoding into out.
func (p *Person) Call(method, path string, body any, want int, out any) {
	p.e.T.Helper()
	code, raw := p.Do(method, path, body)
	if code != want {
		p.e.T.Fatalf("%s %s %s: %d, want %d: %s", p.Name, method, path, code, want, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			p.e.T.Fatalf("%s %s: decode %s: %v", method, path, raw, err)
		}
	}
}

// Socket is p's live connection to a session. A goroutine reads it, since
// a read that times out would close the connection.
type Socket struct {
	t      testing.TB
	Conn   *websocket.Conn
	msgs   chan map[string]any
	closed chan struct{}
	// CloseReason is the close frame's reason once the server closed it.
	CloseReason string
}

// Dial opens p's socket and sends the token.
func (p *Person) Dial(sessionID string) *Socket {
	p.e.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u := "ws" + strings.TrimPrefix(p.e.Server.URL, "http") + "/ws/sessions/" + sessionID
	c, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {p.e.Origin}}})
	if err != nil {
		p.e.T.Fatalf("dial: %v", err)
	}
	p.e.T.Cleanup(func() { c.CloseNow() })
	b, _ := json.Marshal(map[string]string{"token": p.Token()})
	if err := c.Write(ctx, websocket.MessageText, b); err != nil {
		p.e.T.Fatal(err)
	}
	s := &Socket{t: p.e.T, Conn: c, msgs: make(chan map[string]any, 256), closed: make(chan struct{})}
	go func() {
		defer close(s.closed)
		for {
			_, data, err := c.Read(context.Background())
			if err != nil {
				s.CloseReason = websocket.CloseStatus(err).String() + " " + closeText(err)
				return
			}
			var m map[string]any
			if json.Unmarshal(data, &m) == nil {
				s.msgs <- m
			}
		}
	}()
	return s
}

func closeText(err error) string {
	var ce websocket.CloseError
	if errors.As(err, &ce) {
		return ce.Reason
	}
	return ""
}

// Next waits for the next message of a type, skipping others.
func (s *Socket) Next(typ string, timeout time.Duration) (map[string]any, error) {
	deadline := time.After(timeout)
	for {
		select {
		case m := <-s.msgs:
			if m["type"] == typ {
				return m, nil
			}
		case <-s.closed:
			select { // what arrived before the close still counts
			case m := <-s.msgs:
				if m["type"] == typ {
					return m, nil
				}
				continue
			default:
			}
			return nil, fmt.Errorf("closed: %s", s.CloseReason)
		case <-deadline:
			return nil, fmt.Errorf("timed out")
		}
	}
}

// Must is Next, failing the test on a timeout.
func (s *Socket) Must(typ string) map[string]any {
	s.t.Helper()
	m, err := s.Next(typ, 3*time.Second)
	if err != nil {
		s.t.Fatalf("waiting for %q: %v", typ, err)
	}
	return m
}

// Quiet checks no message of a type arrives within d.
func (s *Socket) Quiet(typ string, d time.Duration) {
	s.t.Helper()
	if m, err := s.Next(typ, d); err == nil {
		s.t.Fatalf("unexpected %q: %v", typ, m)
	}
}

// WaitClosed waits for the server to close the socket.
func (s *Socket) WaitClosed() string {
	s.t.Helper()
	select {
	case <-s.closed:
		return s.CloseReason
	case <-time.After(3 * time.Second):
		s.t.Fatal("socket still open")
		return ""
	}
}
