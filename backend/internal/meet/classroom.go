package meet

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/platform/page"
)

// A classroom's meetings (D-168): every meeting made for the classroom, by
// any of its teachers, on its Meetings tab, with how many came; current ones
// or the archive (D-149), like a topic's quizzes by status.

// ClassMeeting is a meeting in a classroom's list.
type ClassMeeting struct {
	Meeting
	Topic      string     `json:"topic"`
	Attended   int        `json:"attended"` // people who joined, the host aside
	ArchivedAt *time.Time `json:"archived_at"`
	Mine       bool       `json:"mine"` // the asking teacher hosts it, so may end, archive or delete it
}

// ClassFilter narrows a classroom's meetings.
type ClassFilter struct {
	View   string // "" current, "archived"
	Status string // "", open or ended
}

// ClassroomMeetings is one page of a classroom's meetings, for its teachers.
func (s *Service) ClassroomMeetings(ctx context.Context, teacherID, classroomID string, f ClassFilter, p page.Request) ([]ClassMeeting, int, error) {
	if _, err := s.classrooms.GetClassroom(ctx, teacherID, classroomID); err != nil {
		return nil, 0, err
	}
	switch {
	case f.View != "" && f.View != "archived":
		return nil, 0, httpx.Invalid(map[string]string{"view": "empty or archived"})
	case f.Status != "" && f.Status != "open" && f.Status != "ended":
		return nil, 0, httpx.Invalid(map[string]string{"status": "open or ended"})
	}
	where := from + ` LEFT JOIN content.topics tp ON tp.id = m.topic_id
		WHERE m.classroom_id::text = $1 AND ($2 = (m.archived_at IS NOT NULL)) AND ($3 = '' OR m.status = $3)
			AND ($4 = '' OR m.title ILIKE $4 OR m.code ILIKE $4)`
	args := []any{classroomID, f.View == "archived", f.Status, p.Like()}
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT count(*)`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+cols+`, coalesce(tp.name, ''), m.archived_at,
			(SELECT count(*)::int FROM meet.attendance a WHERE a.meeting_id = m.id AND a.user_id <> m.host_id)`+where+p.OrderBy(Sorts, "m.id")+p.Limit(), args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ClassMeeting, error) {
		var m ClassMeeting
		err := r.Scan(&m.ID, &m.HostID, &m.HostName, &m.Title, &m.Code, &m.ClassroomID, &m.TopicID, &m.MaxPeople, &m.Status, &m.CreatedAt, &m.EndedAt, &m.Look,
			&m.Topic, &m.ArchivedAt, &m.Attended)
		m.Online = s.hub.count(m.ID)
		m.Mine = m.HostID == teacherID
		return m, err
	})
	return list, total, err
}

func (s *Service) classroomRoutes(r chi.Router) {
	r.Method("GET", "/classrooms/{id}/meetings", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		p := page.Parse(r, Sorts, "created", true)
		q := r.URL.Query()
		list, total, err := s.ClassroomMeetings(r.Context(), auth.MustUser(r.Context()).ID, chi.URLParam(r, "id"), ClassFilter{View: q.Get("view"), Status: q.Get("status")}, p)
		if err != nil {
			return err
		}
		page.Write(w, "meetings", list, total, p)
		return nil
	}))
}
