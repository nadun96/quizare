// Package grading is a classroom's results (D-140, D-184) and attendance
// (D-122): each marked item with the weight it carries in the final result,
// every student's mark on each and their weighted total, and who came to
// the classroom's quiz sessions and meetings. Like the dashboard, it reads
// the other modules' tables and writes only its own.
package grading

import (
	"context"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

type Service struct {
	pool    *pgxpool.Pool
	convert SlideConverter // PowerPoint through Drive, for group presentations (D-166)
	// What groups have in quiz sessions and polls, for the standings (D-195).
	sessionScores, pollScores TeamScores
	peerWork                  map[string]PeerWork // how to read a piece of work for peer review (D-207)
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Key names an item in a student's marks.
func Key(kind, id string) string { return kind + ":" + id }

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

func (s *Service) teaches(ctx context.Context, teacherID, classroomID string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `SELECT name FROM content.classrooms WHERE id = $1 AND content.teaches(id, $2)`, classroomID, teacherID).Scan(&name)
	if err == pgx.ErrNoRows {
		return "", httpx.ErrNotFound
	}
	return name, err
}

// ---------- attendance ----------

// Event is a quiz session or a meeting of the classroom.
type Event struct {
	Kind  string    `json:"kind"` // quiz or meeting
	ID    string    `json:"id"`
	Title string    `json:"title"`
	At    time.Time `json:"at"`
	// A quiz session's quiz, topic and module, so attendance can cover one of them (D-130).
	QuizID   string `json:"quiz_id,omitempty"`
	TopicID  string `json:"topic_id,omitempty"`
	Topic    string `json:"topic,omitempty"`
	ModuleID string `json:"module_id,omitempty"`
	Module   string `json:"module,omitempty"`
}

type Attendee struct {
	UserID        string             `json:"user_id"`
	Name          string             `json:"name"`
	StudentNumber string             `json:"student_number,omitempty"`
	Attended      []string           `json:"attended"` // event ids
	Minutes       map[string]float64 `json:"minutes"`  // meetings: minutes in
}

type Attendance struct {
	Classroom string     `json:"classroom"`
	From      string     `json:"from"`
	To        string     `json:"to"`
	Events    []Event    `json:"events"`
	Students  []Attendee `json:"students"`
}

// Attendance lists the classroom's quiz sessions and meetings between two
// dates (inclusive), and which each active student came to: an attempt in
// a quiz session, having joined a meeting. Tutoring sessions come from the
// tutoring service; the page adds them.
func (s *Service) Attendance(ctx context.Context, teacherID, classroomID string, from, to time.Time) (Attendance, error) {
	name, err := s.teaches(ctx, teacherID, classroomID)
	if err != nil {
		return Attendance{}, err
	}
	out := Attendance{Classroom: name, From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Events: []Event{}, Students: []Attendee{}}
	end := to.AddDate(0, 0, 1)
	rows, err := s.pool.Query(ctx, `
		SELECT 'quiz', s.id::text, s.title, coalesce(s.started_at, s.created_at),
			s.quiz_id::text, coalesce(tp.id::text, ''), coalesce(tp.name, ''), coalesce(md.id::text, ''), coalesce(md.name, '')
		FROM live.sessions s JOIN quiz.quizzes q ON q.id = s.quiz_id
		LEFT JOIN content.topics tp ON tp.id = q.topic_id LEFT JOIN content.modules md ON md.id = tp.module_id
		WHERE s.classroom_id = $1 AND coalesce(s.started_at, s.created_at) >= $2 AND coalesce(s.started_at, s.created_at) < $3
		UNION ALL
		SELECT 'meeting', m.id::text, m.title, m.created_at, '', coalesce(tp.id::text, ''), coalesce(tp.name, ''), coalesce(md.id::text, ''), coalesce(md.name, '')
		FROM meet.meetings m LEFT JOIN content.topics tp ON tp.id = m.topic_id LEFT JOIN content.modules md ON md.id = tp.module_id
		WHERE m.classroom_id = $1 AND m.created_at >= $2 AND m.created_at < $3
		ORDER BY 4, 2`, classroomID, from, end)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Kind, &e.ID, &e.Title, &e.At, &e.QuizID, &e.TopicID, &e.Topic, &e.ModuleID, &e.Module); err != nil {
			rows.Close()
			return out, err
		}
		out.Events = append(out.Events, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	came := map[string][]string{}
	mins := map[string]map[string]float64{}
	rows, err = s.pool.Query(ctx, `
		SELECT a.user_id::text, s.id::text, NULL::float8 FROM live.attempts a JOIN live.sessions s ON s.id = a.session_id
		WHERE s.classroom_id = $1 AND coalesce(s.started_at, s.created_at) >= $2 AND coalesce(s.started_at, s.created_at) < $3
			AND a.state <> 'waiting' AND a.superseded_at IS NULL
		UNION ALL
		SELECT a.user_id::text, m.id::text, extract(epoch FROM a.last_seen - a.first_joined)::float8 / 60
		FROM meet.attendance a JOIN meet.meetings m ON m.id = a.meeting_id
		WHERE m.classroom_id = $1 AND m.created_at >= $2 AND m.created_at < $3`, classroomID, from, end)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var user, event string
		var m *float64
		if err := rows.Scan(&user, &event, &m); err != nil {
			rows.Close()
			return out, err
		}
		came[user] = append(came[user], event)
		if m != nil {
			if mins[user] == nil {
				mins[user] = map[string]float64{}
			}
			mins[user][event] = round(*m, 1)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	rows, err = s.pool.Query(ctx, `SELECT e.user_id::text, u.name, coalesce(e.student_number, '')
		FROM content.enrolments e JOIN auth.users u ON u.id = e.user_id
		WHERE e.classroom_id = $1 AND e.status = 'active' ORDER BY lower(u.name), u.id`, classroomID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Attendee
		if err := rows.Scan(&a.UserID, &a.Name, &a.StudentNumber); err != nil {
			return out, err
		}
		a.Attended = came[a.UserID]
		if a.Attended == nil {
			a.Attended = []string{}
		}
		a.Minutes = mins[a.UserID]
		if a.Minutes == nil {
			a.Minutes = map[string]float64{}
		}
		out.Students = append(out.Students, a)
	}
	return out, rows.Err()
}
