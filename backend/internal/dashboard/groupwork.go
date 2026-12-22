package dashboard

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// A student's group work in a course (D-177), in their to-do list: a group
// presentation still to upload, one their teacher has let them present, a
// classmates' presentation still to peer review, and one on the screen now.
func (s *Service) groupWork(ctx context.Context, userID, classroomID string, w *ClassroomWork) error {
	now := s.now()
	href := "/my/classrooms/" + classroomID + "#pres-h"

	// Groups being made for an assessment (D-187): a group to choose, a leader to vote for.
	srows, err := s.pool.Query(ctx, `SELECT g.id::text, g.name, g.placed_at IS NULL, CASE WHEN g.placed_at IS NULL THEN g.join_until ELSE g.lead_until END
		FROM content.group_sets g JOIN content.enrolments e ON e.classroom_id = g.classroom_id AND e.user_id = $1 AND e.status = 'active'
		CROSS JOIN LATERAL (SELECT EXISTS (SELECT 1 FROM content.enrolment_categories ec JOIN content.categories c ON c.id = ec.category_id WHERE ec.enrolment_id = e.id AND c.set_id = g.id) AS grouped,
			EXISTS (SELECT 1 FROM content.group_votes v JOIN content.categories c ON c.id = v.category_id WHERE v.voter_id = e.id AND c.set_id = g.id) AS voted) x
		WHERE g.classroom_id::text = $2 AND g.led_at IS NULL AND CASE WHEN g.placed_at IS NULL
			THEN (g.join_until IS NULL OR g.join_until > now()) AND NOT x.grouped
			ELSE g.leaders = 'vote' AND g.lead_until > now() AND x.grouped AND NOT x.voted END
		ORDER BY g.created_at`, userID, classroomID)
	if err != nil {
		return err
	}
	if err := each(srows, func(r pgx.Rows) error {
		var joining bool
		it := Item{Kind: "group_choice", Status: "due", Detail: "Vote for your group's leader", Href: "/my/classrooms/" + classroomID + "#groups-h"}
		if err := r.Scan(&it.ID, &it.Title, &joining, &it.At); err != nil {
			return err
		}
		if joining {
			it.Detail = "Choose your group"
		}
		if it.At != nil && it.At.Sub(now) <= dueSoon {
			it.Status = "due_soon"
		}
		w.Due = append(w.Due, it)
		return nil
	}); err != nil {
		return err
	}

	// What's on the course's screen now.
	var title, group string
	err = s.pool.QueryRow(ctx, `SELECT x.title, coalesce(c.public_name, c.name) FROM grading.pres_stage st
		JOIN grading.pres_submissions x ON x.id = st.submission_id JOIN content.categories c ON c.id = x.category_id
		WHERE st.classroom_id::text = $1`, classroomID).Scan(&title, &group)
	switch {
	case err == nil:
		w.Live = append(w.Live, Item{Kind: "group_presentation", ID: "stage", Title: title, Status: "live", Detail: group + " is presenting", Href: href})
	case err != pgx.ErrNoRows:
		return err
	}

	// Each task, for each of the student's groups: nothing uploaded yet, or allowed to present.
	rows, err := s.pool.Query(ctx, `SELECT t.id::text, t.title, t.due_at, coalesce(c.public_name, c.name),
			x.id IS NOT NULL AND x.ready, coalesce(x.allowed_at IS NOT NULL AND x.presented_at IS NULL AND x.ready AND NOT x.files_removed, false)
		FROM grading.pres_tasks t
		JOIN content.enrolments e ON e.classroom_id = t.classroom_id AND e.user_id = $1 AND e.status = 'active'
		JOIN content.enrolment_categories ec ON ec.enrolment_id = e.id JOIN content.categories c ON c.id = ec.category_id AND c.set_id IS NOT DISTINCT FROM t.group_set_id
		LEFT JOIN grading.pres_submissions x ON x.task_id = t.id AND x.category_id = c.id
		WHERE t.classroom_id::text = $2 AND (t.upload_by = 'any' OR ec.role IN ('leader', 'assistant') OR x.id IS NOT NULL)
		LIMIT 200`, userID, classroomID)
	if err != nil {
		return err
	}
	if err := each(rows, func(r pgx.Rows) error {
		var id, title, group string
		var due *time.Time
		var uploaded, canPresent bool
		if err := r.Scan(&id, &title, &due, &group, &uploaded, &canPresent); err != nil {
			return err
		}
		switch {
		case canPresent:
			w.Due = append(w.Due, Item{Kind: "group_presentation", ID: id, Title: title, Status: "due", Detail: group + " may present now", Href: href})
		case !uploaded:
			it := Item{Kind: "group_presentation", ID: id, Title: title, Status: "due", Detail: "Upload " + group + "'s slides", Href: href}
			switch {
			case due == nil:
			case due.Before(now):
				it.Status, it.At = "overdue", due
			case due.Sub(now) <= dueSoon:
				it.Status, it.At = "due_soon", due
			default:
				it.At = due
			}
			w.Due = append(w.Due, it)
		}
		return nil
	}); err != nil {
		return err
	}

	// Classmates' presentations to peer review: shown, not the student's group's, not reviewed yet.
	rows, err = s.pool.Query(ctx, `SELECT x.id::text, t.title, coalesce(c.public_name, c.name)
		FROM grading.pres_submissions x JOIN grading.pres_tasks t ON t.id = x.task_id
		JOIN grading.peer_rounds pc ON pc.id = t.id AND jsonb_array_length(pc.criteria) > 0
		JOIN content.categories c ON c.id = x.category_id
		JOIN content.enrolments e ON e.classroom_id = t.classroom_id AND e.user_id = $1 AND e.status = 'active'
		WHERE t.classroom_id::text = $2
			AND (x.presented_at IS NOT NULL OR EXISTS (SELECT 1 FROM grading.pres_stage st WHERE st.submission_id = x.id))
			AND NOT EXISTS (SELECT 1 FROM content.enrolment_categories ec WHERE ec.enrolment_id = e.id AND ec.category_id = x.category_id)
			AND NOT EXISTS (SELECT 1 FROM grading.peer_allocations pa JOIN grading.peer_marks pm ON pm.allocation_id = pa.id
				WHERE pa.round_id = t.id AND pa.target_id = x.id AND pa.reviewer_id = $1)
		ORDER BY x.presented_at DESC NULLS FIRST LIMIT 200`, userID, classroomID)
	if err != nil {
		return err
	}
	return each(rows, func(r pgx.Rows) error {
		var id, title, group string
		if err := r.Scan(&id, &title, &group); err != nil {
			return err
		}
		w.Due = append(w.Due, Item{Kind: "peer_review", ID: id, Title: title, Status: "due", Detail: "Review " + group + "'s presentation", Href: href})
		return nil
	})
}
