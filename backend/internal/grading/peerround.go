package grading

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"net/http"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// The peer engine (D-207). A round is one activity's peer review: classmates
// mark a whole piece of work (form work) on the teacher's criteria. Rounds
// that share out a number of reviews each do so the first time anyone looks
// once the round is open; rounds where everyone reviews everything make an
// allocation when a review is saved. D-174's presentation reviews are rounds
// too, with their own routes (peer.go).

const (
	PeerSession      = "session"
	PeerTutorial     = "tutorial"
	PeerOffline      = "offline"
	PeerPresentation = "presentation"

	FormWork = "work"

	CountsFeedback = "feedback"
	CountsSeparate = "separate"
)

// Round is an activity's peer review.
type Round struct {
	ID          string `json:"id"`
	ClassroomID string `json:"classroom_id"`
	Kind        string `json:"kind"`
	ItemID      string `json:"item_id"`
	Form        string `json:"form"`
	Title       string `json:"title"` // the activity's
	PeerConfig
	ReviewsEach int        `json:"reviews_each"` // 0: every classmate's work
	Reviewers   string     `json:"reviewers"`    // takers or course
	OpensAt     *time.Time `json:"opens_at"`
	ClosesAt    *time.Time `json:"closes_at"`
	Counts      string     `json:"counts"` // feedback or separate
	AllocatedAt *time.Time `json:"allocated_at"`
}

// Open says whether reviews may be given at t.
func (r Round) Open(t time.Time) bool {
	return len(r.Criteria) > 0 && (r.OpensAt == nil || !t.Before(*r.OpensAt)) && (r.ClosesAt == nil || t.Before(*r.ClosesAt))
}

// Released says whether students may see the reviews of their work at t.
func (r Round) Released(t time.Time, presented bool) bool {
	switch r.Release {
	case "immediate":
		return true
	case "presented":
		return presented
	case "closed":
		return r.ClosesAt != nil && !t.Before(*r.ClosesAt)
	}
	return r.ReleasedAt != nil
}

// RoundInput is what the teacher sets.
type RoundInput struct {
	PeerConfig
	ReviewsEach int        `json:"reviews_each"`
	Reviewers   string     `json:"reviewers"`
	OpensAt     *time.Time `json:"opens_at"`
	ClosesAt    *time.Time `json:"closes_at"`
	Counts      string     `json:"counts"`
}

// activity is what a round belongs to.
type activity struct {
	kind, id, classroomID, title string
	group                        bool    // an offline group assignment
	groupSet                     *string // its group set
}

func (s *Service) activity(ctx context.Context, kind, id string) (activity, error) {
	a := activity{kind: kind, id: id}
	if !isUUID(id) {
		return a, httpx.ErrNotFound
	}
	var q string
	switch kind {
	case PeerSession:
		q = `SELECT coalesce(classroom_id::text, ''), title, false, NULL::text FROM live.sessions WHERE id = $1`
	case PeerTutorial:
		q = `SELECT m.classroom_id::text, t.title, false, NULL::text FROM tutorial.tutorials t JOIN content.topics tp ON tp.id = t.topic_id
			JOIN content.modules m ON m.id = tp.module_id WHERE t.id = $1`
	case PeerOffline:
		q = `SELECT classroom_id::text, title, mode = 'group', group_set_id::text FROM grading.offline_assignments WHERE id = $1`
	default:
		return a, httpx.ErrNotFound
	}
	err := s.pool.QueryRow(ctx, q, id).Scan(&a.classroomID, &a.title, &a.group, &a.groupSet)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, httpx.ErrNotFound
	}
	if err == nil && a.classroomID == "" {
		return a, httpx.NewError(http.StatusConflict, "no_course", "peer review needs a course")
	}
	return a, err
}

func (s *Service) teacherActivity(ctx context.Context, teacherID, kind, id string) (activity, error) {
	a, err := s.activity(ctx, kind, id)
	if err != nil {
		return a, err
	}
	_, err = s.teaches(ctx, teacherID, a.classroomID)
	return a, err
}

const roundCols = `r.id::text, r.classroom_id::text, r.kind, r.item_id::text, r.form, r.criteria, r.combine, r.show_names, r.per_criterion, r.show_comments,
	r.release, r.released_at, r.reviews_each, r.reviewers, r.opens_at, r.closes_at, r.counts, r.allocated_at`

func scanRound(row pgx.Row) (Round, error) {
	var r Round
	var raw []byte
	err := row.Scan(&r.ID, &r.ClassroomID, &r.Kind, &r.ItemID, &r.Form, &raw, &r.Combine, &r.ShowNames, &r.PerCriterion, &r.ShowComments,
		&r.Release, &r.ReleasedAt, &r.ReviewsEach, &r.Reviewers, &r.OpensAt, &r.ClosesAt, &r.Counts, &r.AllocatedAt)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(raw, &r.Criteria); err != nil {
		return r, err
	}
	if r.Criteria == nil {
		r.Criteria = []Criterion{}
	}
	return r, nil
}

// roundOf is the activity's work round, or a new one's defaults (no id).
func (s *Service) roundOf(ctx context.Context, a activity) (Round, error) {
	r, err := scanRound(s.pool.QueryRow(ctx, `SELECT `+roundCols+` FROM grading.peer_rounds r WHERE r.kind = $1 AND r.item_id = $2 AND r.form = 'work'`, a.kind, a.id))
	if errors.Is(err, pgx.ErrNoRows) {
		r = Round{ClassroomID: a.classroomID, Kind: a.kind, ItemID: a.id, Form: FormWork, ReviewsEach: 3, Reviewers: "takers", Counts: CountsFeedback,
			PeerConfig: PeerConfig{Criteria: []Criterion{}, Combine: CombineAverage, PerCriterion: true, ShowComments: true, Release: "closed"}}
		err = nil
	}
	r.Title = a.title
	return r, err
}

func (s *Service) roundByID(ctx context.Context, id string) (Round, activity, error) {
	if !isUUID(id) {
		return Round{}, activity{}, httpx.ErrNotFound
	}
	r, err := scanRound(s.pool.QueryRow(ctx, `SELECT `+roundCols+` FROM grading.peer_rounds r WHERE r.id = $1 AND r.kind <> 'presentation'`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return r, activity{}, httpx.ErrNotFound
	}
	if err != nil {
		return r, activity{}, err
	}
	a, err := s.activity(ctx, r.Kind, r.ItemID)
	r.Title = a.title
	return r, a, err
}

// SetRound saves an activity's work round. Changing the criteria recomputes
// the totals of reviews already given.
func (s *Service) SetRound(ctx context.Context, teacherID, kind, id string, in RoundInput) (Round, error) {
	a, err := s.teacherActivity(ctx, teacherID, kind, id)
	if err != nil {
		return Round{}, err
	}
	bad := map[string]string{}
	in.Criteria = checkCriteria(in.Criteria, bad)
	if in.Combine != CombineSum && in.Combine != CombineAverage && in.Combine != CombinePercent {
		bad["combine"] = "sum, average or percent"
	}
	switch in.Release {
	case "immediate", "manual":
	case "closed":
		if in.ClosesAt == nil {
			bad["closes_at"] = "a closing time, so reviews can be shown then"
		}
	default:
		bad["release"] = "immediate, closed or manual"
	}
	if in.Counts != CountsFeedback && in.Counts != CountsSeparate {
		bad["counts"] = "feedback or separate"
	}
	if in.ReviewsEach < 0 || in.ReviewsEach > 20 {
		bad["reviews_each"] = "0 (everyone's) to 20"
	}
	if in.Reviewers != "takers" && in.Reviewers != "course" {
		bad["reviewers"] = "takers or course"
	}
	if in.OpensAt != nil && in.ClosesAt != nil && !in.ClosesAt.After(*in.OpensAt) {
		bad["closes_at"] = "after it opens"
	}
	if len(bad) > 0 {
		return Round{}, httpx.Invalid(bad)
	}
	raw, _ := json.Marshal(in.Criteria)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var rid string
		if err := tx.QueryRow(ctx, `INSERT INTO grading.peer_rounds (classroom_id, kind, item_id, form, criteria, combine, show_names, per_criterion, show_comments,
				release, released_at, reviews_each, reviewers, opens_at, closes_at, counts)
			VALUES ($1, $2, $3, 'work', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
			ON CONFLICT (kind, item_id, form) DO UPDATE SET criteria = $4, combine = $5, show_names = $6, per_criterion = $7, show_comments = $8,
				release = $9, released_at = $10, reviews_each = $11, reviewers = $12, opens_at = $13, closes_at = $14, counts = $15, updated_at = now()
			RETURNING id::text`,
			a.classroomID, kind, id, raw, in.Combine, in.ShowNames, in.PerCriterion, in.ShowComments, in.Release, in.ReleasedAt,
			in.ReviewsEach, in.Reviewers, in.OpensAt, in.ClosesAt, in.Counts).Scan(&rid); err != nil {
			return err
		}
		if err := retotal(ctx, tx, rid, raw); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "peer_round_set", "peer_round", rid, in)
	})
	if err != nil {
		return Round{}, err
	}
	return s.roundOf(ctx, a)
}

// target is a piece of work in a round, with who it is for the teacher.
type target struct {
	peerTarget
	Kind string // attempt, run, user or group
	Name string
}

// targets are the round's pieces of work, in a steady order.
func (s *Service) targets(ctx context.Context, a activity) ([]target, error) {
	var q string
	kind := ""
	switch {
	case a.kind == PeerSession:
		kind = "attempt"
		q = `SELECT x.id::text, coalesce(u.name, ''), ARRAY[x.user_id::text] FROM (
				SELECT DISTINCT ON (user_id) id, user_id FROM live.attempts WHERE session_id = $1 AND state = 'submitted' ORDER BY user_id, try DESC) x
			LEFT JOIN auth.users u ON u.id = x.user_id ORDER BY lower(u.name), x.id`
	case a.kind == PeerTutorial:
		kind = "run"
		q = `SELECT r.id::text, coalesce(u.name, ''), ARRAY[r.user_id::text] FROM tutorial.runs r LEFT JOIN auth.users u ON u.id = r.user_id
			WHERE r.tutorial_id = $1 AND r.superseded_at IS NULL AND r.finished_at IS NOT NULL ORDER BY lower(u.name), r.id`
	case a.kind == PeerOffline && a.group:
		kind = "group"
		q = `SELECT c.id::text, coalesce(c.public_name, c.name), coalesce((SELECT array_agg(e.user_id::text) FROM content.enrolment_categories ec
				JOIN content.enrolments e ON e.id = ec.enrolment_id WHERE ec.category_id = c.id), '{}')
			FROM grading.offline_assignments o JOIN content.categories c ON c.classroom_id = o.classroom_id AND c.set_id IS NOT DISTINCT FROM o.group_set_id
			WHERE o.id = $1 ORDER BY c.position, lower(c.name)`
	case a.kind == PeerOffline:
		kind = "user"
		q = `SELECT e.user_id::text, coalesce(u.name, ''), ARRAY[e.user_id::text] FROM grading.offline_assignments o
			JOIN content.enrolments e ON e.classroom_id = o.classroom_id AND e.status = 'active' LEFT JOIN auth.users u ON u.id = e.user_id
			WHERE o.id = $1 ORDER BY lower(u.name), e.user_id`
	default:
		return nil, httpx.ErrNotFound
	}
	rows, err := s.pool.Query(ctx, q, a.id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (target, error) {
		t := target{Kind: kind}
		return t, r.Scan(&t.ID, &t.Name, &t.Owners)
	})
}

// reviewerIDs are the students who review: active in the course, and, unless
// the round takes anyone in the course, people who took part.
func (s *Service) reviewerIDs(ctx context.Context, r Round) ([]string, error) {
	takers := `true`
	if r.Reviewers == "takers" {
		switch r.Kind {
		case PeerSession:
			takers = `EXISTS (SELECT 1 FROM live.attempts a WHERE a.session_id = $2 AND a.user_id = e.user_id AND a.state = 'submitted')`
		case PeerTutorial:
			takers = `EXISTS (SELECT 1 FROM tutorial.runs ru WHERE ru.tutorial_id = $2 AND ru.user_id = e.user_id AND ru.superseded_at IS NULL AND ru.finished_at IS NOT NULL)`
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT e.user_id::text FROM content.enrolments e WHERE e.classroom_id = $1 AND e.status = 'active' AND `+takers+`
		AND $2::uuid IS NOT NULL ORDER BY e.user_id`, r.ClassroomID, r.ItemID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ensureAllocated shares the round out once it is open, if it hasn't been.
func (s *Service) ensureAllocated(ctx context.Context, r *Round, a activity) error {
	if r.ID == "" || r.ReviewsEach == 0 || r.AllocatedAt != nil || !r.Open(time.Now()) {
		return nil
	}
	return s.share(ctx, r, a, false)
}

// share hands out reviews under a lock on the round. again first drops what
// hasn't been reviewed yet, then tops everyone up.
func (s *Service) share(ctx context.Context, r *Round, a activity, again bool) error {
	ts, err := s.targets(ctx, a)
	if err != nil {
		return err
	}
	reviewers, err := s.reviewerIDs(ctx, *r)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var at *time.Time
		if err := tx.QueryRow(ctx, `SELECT allocated_at FROM grading.peer_rounds WHERE id = $1 FOR UPDATE`, r.ID).Scan(&at); err != nil {
			return err
		}
		if at != nil && !again {
			r.AllocatedAt = at
			return nil
		}
		if again {
			if _, err := tx.Exec(ctx, `DELETE FROM grading.peer_allocations a WHERE a.round_id = $1
				AND NOT EXISTS (SELECT 1 FROM grading.peer_marks m WHERE m.allocation_id = a.id)`, r.ID); err != nil {
				return err
			}
		}
		have := map[string][]string{}
		rows, err := tx.Query(ctx, `SELECT reviewer_id::text, target_id::text FROM grading.peer_allocations WHERE round_id = $1`, r.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var who, what string
			if err := rows.Scan(&who, &what); err != nil {
				rows.Close()
				return err
			}
			have[who] = append(have[who], what)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		pts := make([]peerTarget, len(ts))
		kinds := map[string]string{}
		for i, t := range ts {
			pts[i] = t.peerTarget
			kinds[t.ID] = t.Kind
		}
		rnd := rand.New(rand.NewSource(time.Now().UnixNano()))
		for who, list := range allocate(reviewers, pts, r.ReviewsEach, have, rnd) {
			for i, what := range list {
				if _, err := tx.Exec(ctx, `INSERT INTO grading.peer_allocations (round_id, reviewer_id, target_kind, target_id, position)
					VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, r.ID, who, kinds[what], what, len(have[who])+i); err != nil {
					return err
				}
			}
		}
		return tx.QueryRow(ctx, `UPDATE grading.peer_rounds SET allocated_at = now() WHERE id = $1 RETURNING allocated_at`, r.ID).Scan(&r.AllocatedAt)
	})
}

// RoundTarget is a piece of work and its reviews, for the teacher.
type RoundTarget struct {
	TargetID string       `json:"target_id"`
	Label    string       `json:"label"` // whose it is
	Reviews  []PeerReview `json:"reviews"`
	Count    int          `json:"count"` // reviews that count
	Mark     float64      `json:"mark"`
	OutOf    float64      `json:"out_of"`
}

// RoundReviewer is a reviewer's progress.
type RoundReviewer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Done int    `json:"done"`
	Owed int    `json:"owed"`
}

// RoundView is the teacher's peer review panel.
type RoundView struct {
	Round     Round           `json:"round"`
	Targets   []RoundTarget   `json:"targets"`
	Reviewers []RoundReviewer `json:"reviewers"`
}

// RoundOf is an activity's peer review for its teachers.
func (s *Service) RoundOf(ctx context.Context, teacherID, kind, id string) (RoundView, error) {
	a, err := s.teacherActivity(ctx, teacherID, kind, id)
	if err != nil {
		return RoundView{}, err
	}
	r, err := s.roundOf(ctx, a)
	if err != nil {
		return RoundView{}, err
	}
	if err := s.ensureAllocated(ctx, &r, a); err != nil {
		return RoundView{}, err
	}
	return s.roundView(ctx, r, a)
}

// Reshare shares the round out again: reviews not given yet are handed out
// afresh, to everyone who reviews now.
func (s *Service) Reshare(ctx context.Context, teacherID, kind, id string) (RoundView, error) {
	a, err := s.teacherActivity(ctx, teacherID, kind, id)
	if err != nil {
		return RoundView{}, err
	}
	r, err := s.roundOf(ctx, a)
	if err != nil {
		return RoundView{}, err
	}
	if r.ID == "" {
		return RoundView{}, httpx.NewError(http.StatusConflict, "no_peer_review", "set up the peer review first")
	}
	if r.ReviewsEach > 0 {
		if err := s.share(ctx, &r, a, true); err != nil {
			return RoundView{}, err
		}
	}
	return s.roundView(ctx, r, a)
}

func (s *Service) roundView(ctx context.Context, r Round, a activity) (RoundView, error) {
	v := RoundView{Round: r, Targets: []RoundTarget{}, Reviewers: []RoundReviewer{}}
	ts, err := s.targets(ctx, a)
	if err != nil {
		return v, err
	}
	for _, t := range ts {
		rt := RoundTarget{TargetID: t.ID, Label: t.Name, Reviews: []PeerReview{}}
		if r.ID != "" {
			if rt.Reviews, err = s.marksOn(ctx, r.ID, t.ID, true); err != nil {
				return v, err
			}
		}
		var totals []float64
		for _, rv := range rt.Reviews {
			if !rv.Excluded {
				totals = append(totals, rv.Total)
			}
		}
		rt.Count = len(totals)
		rt.Mark, rt.OutOf = r.Combined(totals)
		v.Targets = append(v.Targets, rt)
	}
	if r.ID == "" {
		return v, nil
	}
	ids, err := s.reviewerIDs(ctx, r)
	if err != nil {
		return v, err
	}
	// Who reviews: those who may now, and anyone who already has work.
	rows, err := s.pool.Query(ctx, `SELECT u.id::text, coalesce(u.name, ''),
			(SELECT count(*) FROM grading.peer_allocations a JOIN grading.peer_marks m ON m.allocation_id = a.id WHERE a.round_id = $1 AND a.reviewer_id = u.id),
			(SELECT count(*) FROM grading.peer_allocations a WHERE a.round_id = $1 AND a.reviewer_id = u.id)
		FROM auth.users u WHERE u.id::text = ANY($2) OR u.id IN (SELECT reviewer_id FROM grading.peer_allocations WHERE round_id = $1)
		ORDER BY lower(u.name), u.id`, r.ID, ids)
	if err != nil {
		return v, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RoundReviewer])
	if err != nil {
		return v, err
	}
	if r.ReviewsEach == 0 { // everyone's work, but not one's own
		for i := range list {
			n := 0
			for _, t := range ts {
				if !owns(t.Owners, list[i].ID) {
					n++
				}
			}
			list[i].Owed = n
		}
	}
	v.Reviewers = list
	sort.SliceStable(v.Reviewers, func(i, j int) bool { return v.Reviewers[i].Done < v.Reviewers[j].Done })
	return v, nil
}

func owns(owners []string, id string) bool {
	for _, o := range owners {
		if o == id {
			return true
		}
	}
	return false
}

// ExcludeMark leaves a review out (or puts it back); it no longer counts and
// students don't see it.
func (s *Service) ExcludeMark(ctx context.Context, teacherID, allocationID string, excluded bool) error {
	if !isUUID(allocationID) {
		return httpx.ErrNotFound
	}
	var classroom string
	err := s.pool.QueryRow(ctx, `SELECT r.classroom_id::text FROM grading.peer_allocations a JOIN grading.peer_rounds r ON r.id = a.round_id
		JOIN grading.peer_marks m ON m.allocation_id = a.id WHERE a.id = $1`, allocationID).Scan(&classroom)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := s.teaches(ctx, teacherID, classroom); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE grading.peer_marks SET excluded = $2 WHERE allocation_id = $1`, allocationID, excluded); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "peer_mark_excluded", "peer_allocation", allocationID, map[string]bool{"excluded": excluded})
	})
}
