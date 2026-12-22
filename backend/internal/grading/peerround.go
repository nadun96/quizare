package grading

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"sort"
	"strings"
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
	PeerPoll         = "poll"

	FormWork         = "work"
	FormAnswers      = "answers"
	FormContribution = "contribution"

	CountsFeedback = "feedback"
	CountsSeparate = "separate"
	CountsBlend    = "blend"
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
	Questions   []string   `json:"questions"`    // answer review: the questions reviewed (D-208)
	BlendWeight float64    `json:"blend_weight"` // blended: the peer mark's share of the activity's mark (D-209)
	SelfRating  bool       `json:"self_rating"`  // contribution: members rate themselves too
	FactorMin   float64    `json:"factor_min"`   // contribution blended: the factor is held within these
	FactorMax   float64    `json:"factor_max"`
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
	Questions   []string   `json:"questions"`
	BlendWeight float64    `json:"blend_weight"`
	SelfRating  bool       `json:"self_rating"`
	FactorMin   *float64   `json:"factor_min"`
	FactorMax   *float64   `json:"factor_max"`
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
	case PeerPresentation: // contribution only: its work review has its own routes (D-174)
		q = `SELECT classroom_id::text, title, true, group_set_id::text FROM grading.pres_tasks WHERE id = $1`
	case PeerPoll:
		var anonymous bool
		err := s.pool.QueryRow(ctx, `SELECT coalesce(classroom_id::text, ''), title, identity = 'anonymous' FROM poll.polls WHERE id = $1`, id).Scan(&a.classroomID, &a.title, &anonymous)
		if errors.Is(err, pgx.ErrNoRows) {
			return a, httpx.ErrNotFound
		}
		if err == nil && (a.classroomID == "" || anonymous) {
			return a, httpx.NewError(http.StatusConflict, "no_course", "peer review needs a poll in a course that isn't anonymous")
		}
		return a, err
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
	r.release, r.released_at, r.reviews_each, r.reviewers, r.opens_at, r.closes_at, r.counts, r.allocated_at, r.questions::text[],
	r.blend_weight::float8, r.self_rating, r.factor_min::float8, r.factor_max::float8`

func scanRound(row pgx.Row) (Round, error) {
	var r Round
	var raw []byte
	err := row.Scan(&r.ID, &r.ClassroomID, &r.Kind, &r.ItemID, &r.Form, &raw, &r.Combine, &r.ShowNames, &r.PerCriterion, &r.ShowComments,
		&r.Release, &r.ReleasedAt, &r.ReviewsEach, &r.Reviewers, &r.OpensAt, &r.ClosesAt, &r.Counts, &r.AllocatedAt, &r.Questions,
		&r.BlendWeight, &r.SelfRating, &r.FactorMin, &r.FactorMax)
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

// roundOf is the activity's round of that form, or a new one's defaults (no id).
func (s *Service) roundOf(ctx context.Context, a activity, form string) (Round, error) {
	r, err := scanRound(s.pool.QueryRow(ctx, `SELECT `+roundCols+` FROM grading.peer_rounds r WHERE r.kind = $1 AND r.item_id = $2 AND r.form = $3`, a.kind, a.id, form))
	if errors.Is(err, pgx.ErrNoRows) {
		r = Round{ClassroomID: a.classroomID, Kind: a.kind, ItemID: a.id, Form: form, ReviewsEach: 3, Reviewers: "takers", Counts: CountsFeedback, Questions: []string{}, FactorMin: 0.5, FactorMax: 1.5,
			PeerConfig: PeerConfig{Criteria: []Criterion{}, Combine: CombineAverage, PerCriterion: true, ShowComments: true, Release: "closed"}}
		err = nil
	}
	if r.Questions == nil {
		r.Questions = []string{}
	}
	if form == FormContribution && r.ID == "" {
		r.ReviewsEach = 0
		r.Criteria = []Criterion{{ID: "c", Name: "Contribution", Max: 5}}
	}
	r.Title = a.title
	return r, err
}

// checkForm is the form asked for: work unless answers or contribution.
func checkForm(kind, form string) (string, error) {
	switch form {
	case "", FormWork:
		if kind == PeerPresentation {
			return "", httpx.ErrNotFound
		}
		return FormWork, nil
	case FormAnswers:
		if kind == PeerOffline || kind == PeerPresentation {
			return "", httpx.ErrNotFound // no answers to review
		}
		return FormAnswers, nil
	case FormContribution:
		if kind != PeerOffline && kind != PeerPresentation {
			return "", httpx.ErrNotFound // course groups only (D-209)
		}
		return FormContribution, nil
	}
	return "", httpx.ErrNotFound
}

// groupActivity refuses contribution on work done alone.
func groupActivity(a activity, form string) error {
	if form == FormContribution && !a.group {
		return httpx.NewError(http.StatusConflict, "not_group_work", "contribution needs group work")
	}
	return nil
}

func (s *Service) roundByID(ctx context.Context, id string) (Round, activity, error) {
	if !isUUID(id) {
		return Round{}, activity{}, httpx.ErrNotFound
	}
	r, err := scanRound(s.pool.QueryRow(ctx, `SELECT `+roundCols+` FROM grading.peer_rounds r WHERE r.id = $1 AND NOT (r.kind = 'presentation' AND r.form = 'work')`, id))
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
func (s *Service) SetRound(ctx context.Context, teacherID, kind, id, form string, in RoundInput) (Round, error) {
	form, err := checkForm(kind, form)
	if err != nil {
		return Round{}, err
	}
	a, err := s.teacherActivity(ctx, teacherID, kind, id)
	if err != nil {
		return Round{}, err
	}
	if err := groupActivity(a, form); err != nil {
		return Round{}, err
	}
	bad := map[string]string{}
	if form == FormContribution {
		in.ReviewsEach = 0 // everyone in the group rates everyone else
	}
	if in.FactorMin == nil {
		in.FactorMin = ptrF(0.5)
	}
	if in.FactorMax == nil {
		in.FactorMax = ptrF(1.5)
	}
	if *in.FactorMin < 0 || *in.FactorMin > 1 {
		bad["factor_min"] = "0 to 1"
	}
	if *in.FactorMax < 1 || *in.FactorMax > 5 {
		bad["factor_max"] = "1 to 5"
	}
	if in.Counts == CountsBlend && form != FormContribution && (in.BlendWeight <= 0 || in.BlendWeight > 1 || in.BlendWeight != round(in.BlendWeight, 2)) {
		bad["blend_weight"] = "more than 0 and at most 1"
	}
	if in.Counts != CountsBlend || form == FormContribution {
		in.BlendWeight = 0
	}
	if form == FormAnswers {
		qs, err := s.activityQuestions(ctx, a)
		if err != nil {
			return Round{}, err
		}
		known := map[string]bool{}
		for _, q := range qs {
			known[q.ID] = true
		}
		if len(in.Questions) == 0 {
			bad["questions"] = "pick the questions to review"
		}
		for _, q := range in.Questions {
			if !known[q] {
				bad["questions"] = "questions of this activity"
			}
		}
	} else {
		in.Questions = nil
	}
	if in.Questions == nil {
		in.Questions = []string{}
	}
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
	if in.Counts != CountsFeedback && in.Counts != CountsSeparate && in.Counts != CountsBlend {
		bad["counts"] = "feedback, separate or blend"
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
				release, released_at, reviews_each, reviewers, opens_at, closes_at, counts, questions, blend_weight, self_rating, factor_min, factor_max)
			VALUES ($1, $2, $3, $16, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $17::uuid[], $18, $19, $20, $21)
			ON CONFLICT (kind, item_id, form) DO UPDATE SET criteria = $4, combine = $5, show_names = $6, per_criterion = $7, show_comments = $8,
				release = $9, released_at = $10, reviews_each = $11, reviewers = $12, opens_at = $13, closes_at = $14, counts = $15, questions = $17::uuid[],
				blend_weight = $18, self_rating = $19, factor_min = $20, factor_max = $21, updated_at = now()
			RETURNING id::text`,
			a.classroomID, kind, id, raw, in.Combine, in.ShowNames, in.PerCriterion, in.ShowComments, in.Release, in.ReleasedAt,
			in.ReviewsEach, in.Reviewers, in.OpensAt, in.ClosesAt, in.Counts, form, in.Questions, in.BlendWeight, in.SelfRating, *in.FactorMin, *in.FactorMax).Scan(&rid); err != nil {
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
	return s.roundOf(ctx, a, form)
}

// target is a piece of work in a round, with who it is for the teacher.
type target struct {
	peerTarget
	Kind     string // attempt, run, user, group, participant or answer
	Name     string
	Source   string // an answer's attempt, run or participant (D-208)
	Question string // an answer's question
	Group    string // contribution: the member's group (D-209)
}

func ptrF(v float64) *float64 { return &v }

// contributionTargets are the members of the activity's groups.
func (s *Service) contributionTargets(ctx context.Context, a activity) ([]target, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (e.user_id) e.user_id::text, coalesce(u.name, ''), c.id::text, c.position, lower(c.name) AS cn
		FROM content.categories c JOIN content.enrolment_categories ec ON ec.category_id = c.id
		JOIN content.enrolments e ON e.id = ec.enrolment_id AND e.status = 'active' LEFT JOIN auth.users u ON u.id = e.user_id
		WHERE c.classroom_id = $1 AND c.set_id IS NOT DISTINCT FROM $2::uuid ORDER BY e.user_id, c.position, cn`, a.classroomID, a.groupSet)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (target, error) {
		t := target{Kind: "user"}
		var pos int
		var cn string
		err := r.Scan(&t.ID, &t.Name, &t.Group, &pos, &cn)
		t.Owners = []string{t.ID}
		return t, err
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, err
}

// sourceKind is the kind of piece of work answers come from in an activity.
func sourceKind(kind string) string {
	switch kind {
	case PeerSession:
		return "attempt"
	case PeerTutorial:
		return "run"
	case PeerPoll:
		return "participant"
	}
	return ""
}

// answerID names an answer: the same source and question always give the same id.
func answerID(source, question string) string {
	h := md5.Sum([]byte(source + "/" + question))
	x := hex.EncodeToString(h[:])
	return x[0:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:32]
}

// targets are the round's pieces of work, in a steady order: for answer
// review, each answer to a picked question.
func (s *Service) targets(ctx context.Context, r Round, a activity) ([]target, error) {
	if r.Form == FormContribution {
		return s.contributionTargets(ctx, a)
	}
	ts, err := s.workTargets(ctx, a)
	if err != nil || r.Form != FormAnswers {
		return ts, err
	}
	var table, col string
	switch a.kind {
	case PeerSession:
		table, col = "live.answers", "attempt_id"
	case PeerTutorial:
		table, col = "tutorial.answers", "run_id"
	case PeerPoll:
		table, col = "poll.responses", "participant_id"
	default:
		return nil, nil
	}
	ids := make([]string, len(ts))
	for i, t := range ts {
		ids[i] = t.ID
	}
	rows, err := s.pool.Query(ctx, `SELECT `+col+`::text, question_id::text FROM `+table+` WHERE `+col+`::text = ANY($1) AND question_id::text = ANY($2)`, ids, r.Questions)
	if err != nil {
		return nil, err
	}
	answered := map[string]bool{}
	for rows.Next() {
		var src, q string
		if err := rows.Scan(&src, &q); err != nil {
			rows.Close()
			return nil, err
		}
		answered[src+"/"+q] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	qs, err := s.activityQuestions(ctx, a)
	if err != nil {
		return nil, err
	}
	number := map[string]int{}
	for i, q := range qs {
		number[q.ID] = i + 1
	}
	var out []target
	for _, q := range r.Questions {
		for _, t := range ts {
			if answered[t.ID+"/"+q] {
				out = append(out, target{peerTarget: peerTarget{ID: answerID(t.ID, q), Owners: t.Owners}, Kind: "answer", Name: fmt.Sprintf("%s · Q%d", t.Name, number[q]), Source: t.ID, Question: q})
			}
		}
	}
	return out, nil
}

// workTargets are the activity's whole pieces of work.
func (s *Service) workTargets(ctx context.Context, a activity) ([]target, error) {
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
	case a.kind == PeerPoll:
		kind = "participant"
		q = `SELECT p.id::text, coalesce(u.name, ''), ARRAY[p.user_id::text] FROM poll.participants p LEFT JOIN auth.users u ON u.id = p.user_id
			WHERE p.poll_id = $1 AND p.user_id IS NOT NULL AND EXISTS (SELECT 1 FROM poll.responses x WHERE x.participant_id = p.id) ORDER BY lower(u.name), p.id`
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
		case PeerPoll:
			takers = `EXISTS (SELECT 1 FROM poll.participants p JOIN poll.responses x ON x.participant_id = p.id WHERE p.poll_id = $2 AND p.user_id = e.user_id)`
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
	ts, err := s.targets(ctx, *r, a)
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
		byID := map[string]target{}
		groups := map[string][]peerTarget{} // answer review shares out each question on its own
		var order []string
		for _, t := range ts {
			byID[t.ID] = t
			if _, ok := groups[t.Question]; !ok {
				order = append(order, t.Question)
			}
			groups[t.Question] = append(groups[t.Question], t.peerTarget)
		}
		rnd := rand.New(rand.NewSource(time.Now().UnixNano()))
		pos := map[string]int{}
		for who, list := range have {
			pos[who] = len(list)
		}
		for _, q := range order {
			in := map[string]bool{}
			for _, t := range groups[q] {
				in[t.ID] = true
			}
			had := map[string][]string{}
			for who, list := range have {
				for _, id := range list {
					if in[id] {
						had[who] = append(had[who], id)
					}
				}
			}
			for who, list := range allocate(reviewers, groups[q], r.ReviewsEach, had, rnd) {
				for _, what := range list {
					t := byID[what]
					if _, err := tx.Exec(ctx, `INSERT INTO grading.peer_allocations (round_id, reviewer_id, target_kind, target_id, position, source_id, question_id)
						VALUES ($1, $2, $3, $4, $5, nullif($6, '')::uuid, nullif($7, '')::uuid) ON CONFLICT DO NOTHING`, r.ID, who, t.Kind, what, pos[who], t.Source, t.Question); err != nil {
						return err
					}
					pos[who]++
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
	Questions []PeerQuestion  `json:"questions"` // the activity's, to pick for answer review
}

// RoundOf is an activity's peer review for its teachers.
func (s *Service) RoundOf(ctx context.Context, teacherID, kind, id, form string) (RoundView, error) {
	form, err := checkForm(kind, form)
	if err != nil {
		return RoundView{}, err
	}
	a, err := s.teacherActivity(ctx, teacherID, kind, id)
	if err != nil {
		return RoundView{}, err
	}
	if err := groupActivity(a, form); err != nil {
		return RoundView{}, err
	}
	r, err := s.roundOf(ctx, a, form)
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
func (s *Service) Reshare(ctx context.Context, teacherID, kind, id, form string) (RoundView, error) {
	form, err := checkForm(kind, form)
	if err != nil {
		return RoundView{}, err
	}
	a, err := s.teacherActivity(ctx, teacherID, kind, id)
	if err != nil {
		return RoundView{}, err
	}
	r, err := s.roundOf(ctx, a, form)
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
	v := RoundView{Round: r, Targets: []RoundTarget{}, Reviewers: []RoundReviewer{}, Questions: []PeerQuestion{}}
	if a.kind != PeerOffline && a.kind != PeerPresentation {
		var err error
		if v.Questions, err = s.activityQuestions(ctx, a); err != nil {
			return v, err
		}
	}
	ts, err := s.targets(ctx, r, a)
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
	if r.Form == FormContribution { // the others in their group (D-209)
		for i := range list {
			mine := map[string]bool{}
			for _, t := range ts {
				if t.ID == list[i].ID {
					mine[t.Group] = true
				}
			}
			n := 0
			for _, t := range ts {
				if mine[t.Group] && (t.ID != list[i].ID || r.SelfRating) {
					n++
				}
			}
			list[i].Owed = n
		}
	} else if r.ReviewsEach == 0 { // everyone's work, but not one's own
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
