package grading

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Group standings (D-195): every group assessment of a course for one purpose
// - group assignments, presentations, peer reviews, quiz sessions and polls
// run with its groups - with what each group has so far, for a screen the
// teacher presents. The page adds them up, so it can be asked again and again.

const (
	KindSession = "session"
	KindPollRun = "poll"
)

// GroupScore is a group's mark in one assessment.
type GroupScore struct {
	GroupID string  `json:"group_id"`
	Score   float64 `json:"score"`
	Max     float64 `json:"max"`
	Pct     float64 `json:"pct"`
}

// StandingGroup is one of the groups being ranked.
type StandingGroup struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Color   int    `json:"color"`
	Figure  string `json:"figure"` // its avatar (D-203)
	Members int    `json:"members"`
}

// StandingItem is one group assessment.
type StandingItem struct {
	Kind  string       `json:"kind"` // offline, presentation, peer, session or poll
	ID    string       `json:"id"`
	Title string       `json:"title"`
	At    time.Time    `json:"at"`
	Live  bool         `json:"live"` // being answered now
	Marks []GroupScore `json:"marks"`
}

// Standings are the groups and their assessments, oldest first.
type Standings struct {
	Classroom string          `json:"classroom"`
	Purpose   string          `json:"purpose"` // "": the general groups
	Groups    []StandingGroup `json:"groups"`
	Items     []StandingItem  `json:"items"`
}

// TeamScores gives what each course group has in a quiz session or a poll.
type TeamScores func(ctx context.Context, id string) ([]GroupScore, error)

// SetTeamScores gives the service the group results of quiz sessions and polls.
func (s *Service) SetTeamScores(session, poll TeamScores) {
	s.sessionScores, s.pollScores = session, poll
}

func groupScore(id string, score, outOf float64) GroupScore {
	g := GroupScore{GroupID: id, Score: round(score, 2), Max: round(outOf, 2)}
	if outOf > 0 {
		g.Pct = min(100, max(0, round(score/outOf*100, 2)))
	}
	return g
}

// GroupStandings lists what the groups of a purpose ("" is the general ones)
// have in each group assessment, for the course's teachers.
func (s *Service) GroupStandings(ctx context.Context, teacherID, classroomID, setID string) (Standings, error) {
	out := Standings{Groups: []StandingGroup{}, Items: []StandingItem{}}
	if err := s.teachesClass(ctx, teacherID, classroomID); err != nil {
		return out, err
	}
	var set *string
	if setID != "" {
		set = &setID
	}
	err := s.pool.QueryRow(ctx, `SELECT c.name, coalesce(g.name, '') FROM content.classrooms c
		LEFT JOIN content.group_sets g ON g.classroom_id = c.id AND g.id::text = $2
		WHERE c.id = $1 AND ($2::text IS NULL OR g.id IS NOT NULL)`, classroomID, set).Scan(&out.Classroom, &out.Purpose)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, httpx.ErrNotFound
	}
	if err != nil {
		return out, err
	}
	rows, err := s.pool.Query(ctx, `SELECT c.id::text, coalesce(c.public_name, c.name), c.color, coalesce(c.figure, ''),
			(SELECT count(*)::int FROM content.enrolment_categories ec JOIN content.enrolments e ON e.id = ec.enrolment_id WHERE ec.category_id = c.id AND e.status = 'active')
		FROM content.categories c WHERE c.classroom_id = $1 AND c.set_id::text IS NOT DISTINCT FROM $2 ORDER BY c.position, lower(c.name)`, classroomID, set)
	if err != nil {
		return out, err
	}
	if out.Groups, err = pgx.CollectRows(rows, pgx.RowToStructByPos[StandingGroup]); err != nil {
		return out, err
	}
	ours := map[string]bool{}
	ids := make([]string, len(out.Groups))
	for i, g := range out.Groups {
		ours[g.ID], ids[i] = true, g.ID
	}
	if len(ids) == 0 {
		return out, nil
	}

	// Marks teachers give groups: assignments and presentations.
	rows, err = s.pool.Query(ctx, `SELECT 'offline' AS kind, a.id::text, a.title, a.created_at, false,
			coalesce((SELECT jsonb_agg(jsonb_build_object('group_id', g.category_id, 'score', g.score, 'max', a.max_marks)) FROM grading.offline_group_marks g WHERE g.assignment_id = a.id), '[]')
		FROM grading.offline_assignments a WHERE a.classroom_id = $1 AND a.mode = 'group' AND a.group_set_id::text IS NOT DISTINCT FROM $2
		UNION ALL SELECT 'presentation', t.id::text, t.title, t.created_at, false,
			coalesce((SELECT jsonb_agg(jsonb_build_object('group_id', x.category_id, 'score', x.mark, 'max', t.out_of)) FROM grading.pres_submissions x WHERE x.task_id = t.id AND x.mark IS NOT NULL), '[]')
		FROM grading.pres_tasks t WHERE t.classroom_id = $1 AND t.out_of > 0 AND t.group_set_id::text IS NOT DISTINCT FROM $2
		UNION ALL SELECT 'peer', t.id::text, t.title, t.created_at, false, '[]'
		FROM grading.pres_tasks t JOIN grading.peer_configs p ON p.task_id = t.id
		WHERE t.classroom_id = $1 AND jsonb_array_length(p.criteria) > 0 AND t.group_set_id::text IS NOT DISTINCT FROM $2
		UNION ALL SELECT 'session', s.id::text, s.title, s.created_at, s.status = 'live', '[]'
		FROM live.sessions s WHERE s.classroom_id = $1 AND EXISTS (SELECT 1 FROM live.teams m WHERE m.session_id = s.id AND m.category_id::text = ANY($3))
		UNION ALL SELECT 'poll', p.id::text, p.title, p.created_at, p.status = 'open', '[]'
		FROM poll.polls p WHERE p.classroom_id = $1 AND p.scoring AND p.groups <> 'off' AND EXISTS (SELECT 1 FROM poll.groups m WHERE m.poll_id = p.id AND m.category_id::text = ANY($3))`,
		classroomID, set, ids)
	if err != nil {
		return out, err
	}
	if out.Items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[StandingItem]); err != nil {
		return out, err
	}
	for i := range out.Items {
		it := &out.Items[i]
		var marks []GroupScore
		switch {
		case it.Kind == "peer":
			c, err := s.peerConfig(ctx, it.ID)
			if err != nil {
				return out, err
			}
			res, err := s.peerResults(ctx, c, it.ID)
			if err != nil {
				return out, err
			}
			for _, r := range res {
				if r.Count > 0 {
					marks = append(marks, GroupScore{GroupID: r.GroupID, Score: r.Mark, Max: r.OutOf})
				}
			}
		case it.Kind == KindSession && s.sessionScores != nil:
			marks, err = s.sessionScores(ctx, it.ID)
		case it.Kind == KindPollRun && s.pollScores != nil:
			marks, err = s.pollScores(ctx, it.ID)
		default:
			marks = it.Marks
		}
		if err != nil {
			return out, err
		}
		it.Marks = []GroupScore{}
		for _, m := range marks {
			if ours[m.GroupID] {
				it.Marks = append(it.Marks, groupScore(m.GroupID, m.Score, m.Max))
			}
		}
	}
	sort.SliceStable(out.Items, func(a, b int) bool { return out.Items[a].At.Before(out.Items[b].At) })
	return out, nil
}

func (s *Service) standingsRoutes(r chi.Router) {
	r.Method("GET", "/classrooms/{id}/group-standings", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		v, err := s.GroupStandings(r.Context(), uid(r), chi.URLParam(r, "id"), r.URL.Query().Get("set_id"))
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, v)
		return nil
	}))
}
