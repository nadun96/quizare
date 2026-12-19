package grading

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Reports of part of a classroom (D-160): the class report of one module,
// topic, item (quiz, tutorial, poll or offline assignment), or one run of a
// quiz. Its totals and group marks are of what it covers; its setup
// (weights, which mark is used) stays the whole report's.

// ReportScope is what a report covers.
type ReportScope struct {
	Kind  string `json:"kind"`  // all, module, topic, item or session
	ID    string `json:"id"`    // the module, topic or session; an item's kind:id
	Label string `json:"label"` // its name, for headings and files
}

// SessionID is the quiz session a report is of, or "".
func (sc ReportScope) SessionID() string {
	if sc.Kind == "session" {
		return sc.ID
	}
	return ""
}

// ReportSession is one run of a quiz in the classroom.
type ReportSession struct {
	ID        string     `json:"id"`
	QuizID    string     `json:"quiz_id"`
	Title     string     `json:"title"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
	Students  int        `json:"students"` // who took part
	Status    string     `json:"status"`
	Results   int        `json:"results"` // valid results
	Avg       *float64   `json:"avg"`     // their average percentage
}

// keepAttended drops, from a report of part of the classroom, the students who
// didn't take part (D-163): in a session, those with no attempt in it;
// otherwise those with no mark on what it covers. Their absence then leaves
// group marks alone too.
func (s *Service) keepAttended(ctx context.Context, classroomID, attended string, subs map[string]map[string][]submission, rep *ClassReport) error {
	if rep.Scope.Kind == "all" {
		return nil
	}
	on := attended == "1"
	if attended == "" {
		if err := s.pool.QueryRow(ctx, `SELECT coalesce((SELECT attended_only FROM grading.report_options WHERE classroom_id = $1), false)`, classroomID).Scan(&on); err != nil {
			return err
		}
	}
	rep.AttendedOnly = on
	if !on {
		return nil
	}
	took := map[string]bool{}
	if id := rep.Scope.SessionID(); id != "" {
		rows, err := s.pool.Query(ctx, `SELECT DISTINCT user_id::text FROM live.attempts WHERE session_id = $1`, id)
		if err != nil {
			return err
		}
		users, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, u := range users {
			took[u] = true
		}
	} else {
		for user, byItem := range subs {
			for _, it := range rep.Items {
				if len(byItem[Key(it.Kind, it.ID)]) > 0 {
					took[user] = true
				}
			}
		}
	}
	kept := rep.Students[:0]
	for _, st := range rep.Students {
		if took[st.UserID] {
			kept = append(kept, st)
		}
	}
	rep.Students = kept
	return nil
}

var errScope = httpx.Invalid(map[string]string{"scope": "this isn't part of this classroom's report"})

// scopeReport lists the classroom's quiz sessions and keeps only the items
// the scope covers. An item or session asked for by name is shown even when
// the report leaves it out.
func (s *Service) scopeReport(ctx context.Context, classroomID, scope string, rep *ClassReport) error {
	rows, err := s.pool.Query(ctx, `SELECT se.id::text, se.quiz_id::text, se.title, coalesce(se.started_at, se.created_at), se.ended_at,
			(SELECT count(DISTINCT a.user_id)::int FROM live.attempts a WHERE a.session_id = se.id), se.status,
			(SELECT count(*)::int FROM eval.results r WHERE r.session_id = se.id AND NOT r.invalidated AND r.counts),
			(SELECT round(avg(r.pct), 1)::float8 FROM eval.results r WHERE r.session_id = se.id AND NOT r.invalidated AND r.counts)
		FROM live.sessions se WHERE se.classroom_id = $1 ORDER BY coalesce(se.started_at, se.created_at) DESC, se.id LIMIT 500`, classroomID)
	if err != nil {
		return err
	}
	if rep.Sessions, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ReportSession, error) {
		var x ReportSession
		return x, r.Scan(&x.ID, &x.QuizID, &x.Title, &x.StartedAt, &x.EndedAt, &x.Students, &x.Status, &x.Results, &x.Avg)
	}); err != nil {
		return err
	}
	rep.Scope = ReportScope{Kind: "all", Label: rep.Classroom}
	if scope == "" || scope == "all" {
		return nil
	}
	kind, id, _ := strings.Cut(scope, ":")
	keep := func(it ReportItem) bool { return false }
	switch kind {
	case "module", "topic":
		for _, it := range rep.Items {
			if (kind == "module" && it.ModuleID == id) || (kind == "topic" && it.TopicID == id) {
				rep.Scope = ReportScope{Kind: kind, ID: id, Label: it.Module}
				if kind == "topic" {
					rep.Scope.Label = it.Topic
				}
				break
			}
		}
		keep = func(it ReportItem) bool {
			return (kind == "module" && it.ModuleID == id) || (kind == "topic" && it.TopicID == id)
		}
	case "item":
		for _, it := range rep.Items {
			if Key(it.Kind, it.ID) == id {
				rep.Scope = ReportScope{Kind: kind, ID: id, Label: it.Title}
			}
		}
		keep = func(it ReportItem) bool { return Key(it.Kind, it.ID) == id }
	case "session":
		var quiz string
		for _, x := range rep.Sessions {
			if x.ID == id {
				quiz = x.QuizID
				rep.Scope = ReportScope{Kind: kind, ID: id, Label: x.Title + ", " + x.StartedAt.Format("2 Jan 2006 15:04")}
			}
		}
		keep = func(it ReportItem) bool { return quiz != "" && Key(it.Kind, it.ID) == Key("quiz", quiz) }
	default:
		return errScope
	}
	if rep.Scope.Kind == "all" {
		return errScope
	}
	kept := rep.Items[:0]
	for _, it := range rep.Items {
		if keep(it) {
			if kind == "item" || kind == "session" {
				it.Included = true
			}
			kept = append(kept, it)
		}
	}
	rep.Items = kept
	if len(rep.Items) == 0 {
		return errScope
	}
	return nil
}
