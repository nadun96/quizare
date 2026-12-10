package grading

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// A course's assessments (D-172): everything its students do or are marked
// on, in one list: quizzes, tutorials, polls, group presentations, meetings,
// readings (self-paced presentations, D-76), offline assignments and peer
// reviews. Each carries how often it ran (its sessions), when it last did,
// and the page that has its sessions, reports and attendance.

// Assessment is one item of a course.
type Assessment struct {
	Kind     string     `json:"kind"` // quiz, tutorial, poll, presentation, meeting, reading, offline
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Topic    string     `json:"topic"`
	Module   string     `json:"module"`
	TopicID  string     `json:"topic_id"`
	Status   string     `json:"status"`
	Sessions int        `json:"sessions"` // runs: quiz sessions, poll runs, live presentations, meetings
	People   int        `json:"people"`   // who took part, in all
	LastAt   *time.Time `json:"last_at"`  // the last run, or when it was made
	Archived bool       `json:"archived"`
	Ref      string     `json:"ref"` // a meeting's code
}

const assessmentsSQL = `
	SELECT 'quiz', q.id::text, q.title, tp.name, m.name, tp.id::text, q.status,
		(SELECT count(*)::int FROM live.sessions s WHERE s.quiz_id = q.id AND s.classroom_id = m.classroom_id),
		(SELECT count(DISTINCT a.user_id)::int FROM live.attempts a JOIN live.sessions s ON s.id = a.session_id WHERE s.quiz_id = q.id AND s.classroom_id = m.classroom_id),
		coalesce((SELECT max(coalesce(s.started_at, s.created_at)) FROM live.sessions s WHERE s.quiz_id = q.id AND s.classroom_id = m.classroom_id), q.created_at),
		q.status = 'archived', ''
	FROM quiz.quizzes q JOIN content.topics tp ON tp.id = q.topic_id JOIN content.modules m ON m.id = tp.module_id
	WHERE m.classroom_id = $1
	UNION ALL
	SELECT 'tutorial', t.id::text, t.title, tp.name, m.name, tp.id::text, t.status, 0,
		(SELECT count(DISTINCT r.user_id)::int FROM tutorial.runs r WHERE r.tutorial_id = t.id),
		coalesce(t.published_at, t.created_at), false, ''
	FROM tutorial.tutorials t JOIN content.topics tp ON tp.id = t.topic_id JOIN content.modules m ON m.id = tp.module_id
	WHERE m.classroom_id = $1
	UNION ALL
	SELECT 'poll', p.id::text, p.title, coalesce(tp.name, ''), coalesce(m.name, ''), coalesce(tp.id::text, ''), p.status,
		(SELECT count(*)::int FROM poll.runs r WHERE r.poll_id = p.id),
		(SELECT count(*)::int FROM poll.participants x WHERE x.poll_id = p.id),
		coalesce(p.opened_at, p.created_at), p.archived_at IS NOT NULL, ''
	FROM poll.polls p LEFT JOIN content.topics tp ON tp.id = p.topic_id LEFT JOIN content.modules m ON m.id = tp.module_id
	WHERE p.classroom_id = $1
	UNION ALL
	SELECT 'presentation', t.id::text, t.title, coalesce(tp.name, ''), coalesce(m.name, ''), coalesce(tp.id::text, ''), 'open', 0,
		(SELECT count(*)::int FROM grading.pres_submissions x WHERE x.task_id = t.id AND x.ready),
		coalesce(t.due_at, t.created_at), false, ''
	FROM grading.pres_tasks t LEFT JOIN content.topics tp ON tp.id = t.topic_id LEFT JOIN content.modules m ON m.id = tp.module_id
	WHERE t.classroom_id = $1
	UNION ALL
	SELECT 'meeting', mt.id::text, mt.title, coalesce(tp.name, ''), coalesce(m.name, ''), coalesce(tp.id::text, ''), mt.status, 1,
		(SELECT count(*)::int FROM meet.attendance a WHERE a.meeting_id = mt.id AND a.user_id <> mt.host_id),
		mt.created_at, mt.archived_at IS NOT NULL, mt.code
	FROM meet.meetings mt LEFT JOIN content.topics tp ON tp.id = mt.topic_id LEFT JOIN content.modules m ON m.id = tp.module_id
	WHERE mt.classroom_id = $1
	UNION ALL
	SELECT 'reading', pr.id::text, pr.title, tp.name, m.name, tp.id::text, pr.status,
		(SELECT count(*)::int FROM presentation.lives l WHERE l.presentation_id = pr.id),
		(SELECT count(*)::int FROM presentation.viewers v WHERE v.presentation_id = pr.id),
		coalesce(pr.published_at, pr.created_at), false, ''
	FROM presentation.presentations pr JOIN content.topics tp ON tp.id = pr.topic_id JOIN content.modules m ON m.id = tp.module_id
	WHERE m.classroom_id = $1
	UNION ALL
	SELECT 'offline', a.id::text, a.title, tp.name, m.name, tp.id::text, CASE WHEN a.released_at IS NULL THEN 'marking' ELSE 'released' END, 0,
		(SELECT count(*)::int FROM grading.offline_marks x WHERE x.assignment_id = a.id),
		coalesce(a.due_at, a.created_at), false, ''
	FROM grading.offline_assignments a JOIN content.topics tp ON tp.id = a.topic_id JOIN content.modules m ON m.id = tp.module_id
	WHERE a.classroom_id = $1`

// Assessments lists a course's assessments, newest first.
func (s *Service) Assessments(ctx context.Context, teacherID, classroomID string) ([]Assessment, error) {
	if err := s.teachesClass(ctx, teacherID, classroomID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT * FROM (`+assessmentsSQL+`) x ORDER BY 10 DESC`, classroomID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Assessment, error) {
		var a Assessment
		return a, r.Scan(&a.Kind, &a.ID, &a.Title, &a.Topic, &a.Module, &a.TopicID, &a.Status, &a.Sessions, &a.People, &a.LastAt, &a.Archived, &a.Ref)
	})
}

func (s *Service) assessmentRoutes(r chi.Router) {
	r.Method("GET", "/classrooms/{id}/assessments", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		list, err := s.Assessments(r.Context(), uid(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"assessments": list})
		return nil
	}))
}
