package grading

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// A student's side of a peer round (D-207): the work they review, one piece
// at a time and without names, and the reviews of their own work once the
// teacher releases them.

// PeerAnswer is a question and a student's answer to it, as a reviewer sees it.
type PeerAnswer struct {
	QuestionID string `json:"-"`
	Question   any    `json:"question"`
	Response   any    `json:"response"`
}

// PeerWork reads a piece of work's answers (an attempt's or a run's).
type PeerWork func(ctx context.Context, targetID string) ([]PeerAnswer, error)

// SetPeerWork says how to read the work of a kind of target.
func (s *Service) SetPeerWork(targetKind string, f PeerWork) {
	if s.peerWork == nil {
		s.peerWork = map[string]PeerWork{}
	}
	s.peerWork[targetKind] = f
}

var (
	errPeerClosed = httpx.NewError(http.StatusConflict, "peer_closed", "reviews can't be given now")
	errOwnWork    = httpx.NewError(http.StatusForbidden, "own_work", "you can't review your own work")
)

// reviewItem is a piece of work a student reviews.
type reviewItem struct {
	target
	Label string
	Mine  *PeerReview
}

// activeIn says whether the user is an active student of the course.
func (s *Service) activeIn(ctx context.Context, userID, classroomID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM content.enrolments WHERE classroom_id = $1 AND user_id = $2 AND status = 'active')`, classroomID, userID).Scan(&ok)
	return ok, err
}

func shuffleKey(a, b string) string {
	h := sha256.Sum256([]byte(a + "/" + b))
	return string(h[:])
}

// toReview is what the user reviews in the round, in their own order. In a
// round where everyone reviews everything, that is every piece of work that
// isn't theirs, if they may review.
func (s *Service) toReview(ctx context.Context, r Round, a activity, userID string, ts []target) ([]reviewItem, error) {
	byID := map[string]target{}
	for _, t := range ts {
		byID[t.ID] = t
	}
	var list []reviewItem
	if r.Form == FormContribution { // the others in their group (D-209)
		mine := map[string]bool{}
		for _, t := range ts {
			if t.ID == userID {
				mine[t.Group] = true
			}
		}
		for _, t := range ts {
			if mine[t.Group] && (t.ID != userID || r.SelfRating) {
				list = append(list, reviewItem{target: t})
			}
		}
	} else if r.ReviewsEach > 0 {
		rows, err := s.pool.Query(ctx, `SELECT target_id::text, target_kind FROM grading.peer_allocations WHERE round_id = $1 AND reviewer_id = $2 ORDER BY position, created_at`, r.ID, userID)
		if err != nil {
			return nil, err
		}
		type alloc struct{ id, kind string }
		got, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (alloc, error) {
			var x alloc
			return x, row.Scan(&x.id, &x.kind)
		})
		if err != nil {
			return nil, err
		}
		for _, x := range got {
			t, ok := byID[x.id]
			if !ok { // no longer part of the activity (say, a newer try)
				t = target{peerTarget: peerTarget{ID: x.id}, Kind: x.kind}
			}
			list = append(list, reviewItem{target: t})
		}
	} else {
		ids, err := s.reviewerIDs(ctx, r)
		if err != nil {
			return nil, err
		}
		if !contains(ids, userID) {
			return nil, nil
		}
		for _, t := range ts {
			if !owns(t.Owners, userID) {
				list = append(list, reviewItem{target: t})
			}
		}
		sort.SliceStable(list, func(i, j int) bool { return shuffleKey(userID, list[i].ID) < shuffleKey(userID, list[j].ID) })
	}
	mine, err := s.marksBy(ctx, r.ID, userID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		it := &list[i]
		switch it.Kind {
		case "user", "group":
			it.Label = it.Name
		case "answer":
			it.Label = fmt.Sprintf("Answer %d", i+1)
		default:
			it.Label = fmt.Sprintf("Classmate %d", i+1)
		}
		if m, ok := mine[it.ID]; ok {
			m.ID, m.ReviewerID, m.Reviewer, m.Excluded = "", "", "", false
			it.Mine = &m
		}
	}
	return list, nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// marksBy are a reviewer's reviews in a round, by target.
func (s *Service) marksBy(ctx context.Context, roundID, userID string) (map[string]PeerReview, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.target_id::text, m.scores, m.total::float8, m.comment, m.updated_at
		FROM grading.peer_allocations a JOIN grading.peer_marks m ON m.allocation_id = a.id WHERE a.round_id = $1 AND a.reviewer_id = $2`, roundID, userID)
	if err != nil {
		return nil, err
	}
	out := map[string]PeerReview{}
	for rows.Next() {
		var id string
		var raw []byte
		var p PeerReview
		if err := rows.Scan(&id, &raw, &p.Total, &p.Comment, &p.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal(raw, &p.Scores)
		out[id] = p
	}
	return out, rows.Err()
}

// MyRoundInfo is what a student sees of a round.
type MyRoundInfo struct {
	ID          string      `json:"id"`
	Kind        string      `json:"kind"`
	Form        string      `json:"form"`
	Title       string      `json:"title"`
	Criteria    []Criterion `json:"criteria"`
	OpensAt     *time.Time  `json:"opens_at"`
	ClosesAt    *time.Time  `json:"closes_at"`
	Open        bool        `json:"open"`
	ClassroomID string      `json:"classroom_id"`
}

// MyReviewItem is a piece of work to review, and the student's review of it.
type MyReviewItem struct {
	TargetID string      `json:"target_id"`
	Label    string      `json:"label"`
	Done     bool        `json:"done"`
	Mine     *PeerReview `json:"mine"`
}

// Received are the reviews of a student's own work.
type Received struct {
	Released bool         `json:"released"`
	Count    int          `json:"count"`
	Mark     float64      `json:"mark"`
	OutOf    float64      `json:"out_of"`
	Reviews  []PeerReview `json:"reviews"`
}

// MyRound is a student's side of a round.
type MyRound struct {
	Round    MyRoundInfo    `json:"round"`
	ToReview []MyReviewItem `json:"to_review"`
	Received *Received      `json:"received"` // only when some of the work is theirs
}

// studentRound loads a round for one of its course's active students.
func (s *Service) studentRound(ctx context.Context, userID, roundID string) (Round, activity, []target, error) {
	r, a, err := s.roundByID(ctx, roundID)
	if err != nil {
		return r, a, nil, err
	}
	ok, err := s.activeIn(ctx, userID, r.ClassroomID)
	if err != nil {
		return r, a, nil, err
	}
	if !ok || len(r.Criteria) == 0 {
		return r, a, nil, httpx.ErrNotFound
	}
	if err := s.ensureAllocated(ctx, &r, a); err != nil {
		return r, a, nil, err
	}
	ts, err := s.targets(ctx, r, a)
	return r, a, ts, err
}

// MyRoundOf is a student's side of a round.
func (s *Service) MyRoundOf(ctx context.Context, userID, roundID string) (MyRound, error) {
	r, a, ts, err := s.studentRound(ctx, userID, roundID)
	if err != nil {
		return MyRound{}, err
	}
	now := time.Now()
	v := MyRound{Round: MyRoundInfo{ID: r.ID, Kind: r.Kind, Form: r.Form, Title: r.Title, Criteria: r.Criteria, OpensAt: r.OpensAt, ClosesAt: r.ClosesAt, Open: r.Open(now), ClassroomID: r.ClassroomID},
		ToReview: []MyReviewItem{}}
	items, err := s.toReview(ctx, r, a, userID, ts)
	if err != nil {
		return v, err
	}
	for _, it := range items {
		v.ToReview = append(v.ToReview, MyReviewItem{TargetID: it.ID, Label: it.Label, Done: it.Mine != nil, Mine: it.Mine})
	}
	about := map[string]string{}
	if r.Form == FormAnswers {
		qs, err := s.activityQuestions(ctx, a)
		if err != nil {
			return v, err
		}
		for _, q := range qs {
			about[q.ID] = q.Text
		}
	}
	for _, t := range ts {
		if !owns(t.Owners, userID) {
			continue
		}
		if v.Received == nil {
			v.Received = &Received{Released: r.Released(now, false), Reviews: []PeerReview{}}
		}
		rec := v.Received
		reviews, err := s.marksOn(ctx, r.ID, t.ID, false)
		if err != nil {
			return v, err
		}
		totals := make([]float64, len(reviews))
		for i, rv := range reviews {
			totals[i] = rv.Total
		}
		rec.Count += len(reviews)
		mark, outOf := r.Combined(totals)
		if len(reviews) > 0 { // several answers: the sum of their marks
			rec.Mark, rec.OutOf = round(rec.Mark+mark, 2), rec.OutOf+outOf
		} else if rec.OutOf == 0 {
			rec.OutOf = outOf
		}
		if !rec.Released {
			continue
		}
		// Shuffled, so the order gives nobody away.
		sort.SliceStable(reviews, func(i, j int) bool { return shuffleKey(t.ID, reviews[i].ID) < shuffleKey(t.ID, reviews[j].ID) })
		for _, rv := range reviews {
			rv.ID, rv.ReviewerID, rv.Excluded, rv.About = "", "", false, about[t.Question]
			if !r.ShowNames {
				rv.Reviewer = ""
			}
			if !r.PerCriterion {
				rv.Scores = nil
			}
			if !r.ShowComments {
				rv.Comment = ""
			}
			rec.Reviews = append(rec.Reviews, rv)
		}
	}
	if v.Received != nil && !v.Received.Released {
		v.Received.Mark = 0
	}
	return v, nil
}

// TargetWork is a piece of work to review.
type TargetWork struct {
	TargetID string       `json:"target_id"`
	Label    string       `json:"label"`
	Answers  []PeerAnswer `json:"answers"`
	Mine     *PeerReview  `json:"mine"`
}

// findItem is the piece of work in the student's list, or why not.
func (s *Service) findItem(ctx context.Context, r Round, a activity, ts []target, userID, targetID string) (reviewItem, error) {
	items, err := s.toReview(ctx, r, a, userID, ts)
	if err != nil {
		return reviewItem{}, err
	}
	for _, it := range items {
		if it.ID == targetID {
			return it, nil
		}
	}
	for _, t := range ts {
		if t.ID == targetID && owns(t.Owners, userID) {
			return reviewItem{}, errOwnWork
		}
	}
	return reviewItem{}, httpx.ErrNotFound
}

// MyTargetWork is a piece of work the student reviews, with their review.
func (s *Service) MyTargetWork(ctx context.Context, userID, roundID, targetID string) (TargetWork, error) {
	r, a, ts, err := s.studentRound(ctx, userID, roundID)
	if err != nil {
		return TargetWork{}, err
	}
	it, err := s.findItem(ctx, r, a, ts, userID, targetID)
	if err != nil {
		return TargetWork{}, err
	}
	w := TargetWork{TargetID: it.ID, Label: it.Label, Answers: []PeerAnswer{}, Mine: it.Mine}
	kind, source := it.Kind, it.ID
	if kind == "answer" {
		kind, source = sourceKind(r.Kind), it.Source
	}
	f := s.peerWork[kind]
	if kind == "participant" {
		f = s.pollWork
	}
	if f == nil {
		return w, nil
	}
	answers, err := f(ctx, source)
	if err != nil {
		return w, err
	}
	for _, x := range answers {
		if it.Kind != "answer" || x.QuestionID == it.Question {
			w.Answers = append(w.Answers, x)
		}
	}
	return w, nil
}

// checkScores checks a review against the criteria: every one marked, within
// its marks.
func checkScores(criteria []Criterion, in *PeerInput) (map[string]float64, float64, error) {
	in.Comment = strings.TrimSpace(in.Comment)
	bad := map[string]string{}
	total := 0.0
	clean := map[string]float64{}
	for _, cr := range criteria {
		v, ok := in.Scores[cr.ID]
		switch {
		case !ok:
			bad["scores."+cr.ID] = "give a mark for " + cr.Name
		case v < 0 || v > cr.Max || v != round(v, 2):
			bad["scores."+cr.ID] = fmt.Sprintf("%s: 0 to %g", cr.Name, cr.Max)
		default:
			clean[cr.ID] = v
			total += v
		}
	}
	if utf8.RuneCountInString(in.Comment) > 1000 {
		bad["comment"] = "at most 1000 characters"
	}
	if len(bad) > 0 {
		return nil, 0, httpx.Invalid(bad)
	}
	return clean, total, nil
}

// ReviewTarget saves the student's review of a piece of work while the round is open.
func (s *Service) ReviewTarget(ctx context.Context, userID, roundID, targetID string, in PeerInput) error {
	r, a, ts, err := s.studentRound(ctx, userID, roundID)
	if err != nil {
		return err
	}
	if !r.Open(time.Now()) {
		return errPeerClosed
	}
	it, err := s.findItem(ctx, r, a, ts, userID, targetID)
	if err != nil {
		return err
	}
	clean, total, err := checkScores(r.Criteria, &in)
	if err != nil {
		return err
	}
	return saveMark(ctx, s.pool, r.ID, userID, it.target, clean, total, in.Comment)
}

// PeerOwed is a round in which a student still has reviews to give.
type PeerOwed struct {
	RoundID   string     `json:"round_id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Classroom string     `json:"classroom"`
	Left      int        `json:"left"`
	ClosesAt  *time.Time `json:"closes_at"`
}

// Owed are the open rounds of the course ("": every course of theirs) in
// which the student has reviews left.
func (s *Service) Owed(ctx context.Context, userID, classroomID string) ([]PeerOwed, error) {
	out := []PeerOwed{}
	rows, err := s.pool.Query(ctx, `SELECT r.id::text, c.name FROM grading.peer_rounds r JOIN content.classrooms c ON c.id = r.classroom_id AND c.archived_at IS NULL
		WHERE ($1 = '' OR r.classroom_id::text = $1) AND NOT (r.kind = 'presentation' AND r.form = 'work') AND jsonb_array_length(r.criteria) > 0
			AND (r.opens_at IS NULL OR r.opens_at <= now()) AND (r.closes_at IS NULL OR r.closes_at > now())
			AND EXISTS (SELECT 1 FROM content.enrolments e WHERE e.classroom_id = r.classroom_id AND e.user_id = $2 AND e.status = 'active')
		ORDER BY r.closes_at NULLS LAST, r.created_at`, classroomID, userID)
	if err != nil {
		return out, err
	}
	type row struct{ id, classroom string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.id, &x.classroom)
	})
	if err != nil {
		return out, err
	}
	for _, x := range list {
		r, a, ts, err := s.studentRound(ctx, userID, x.id)
		if errors.Is(err, httpx.ErrNotFound) {
			continue
		}
		if err != nil {
			return out, err
		}
		items, err := s.toReview(ctx, r, a, userID, ts)
		if err != nil {
			return out, err
		}
		left := 0
		for _, it := range items {
			if it.Mine == nil {
				left++
			}
		}
		if left > 0 {
			out = append(out, PeerOwed{RoundID: r.ID, Kind: r.Kind, Title: r.Title, Classroom: x.classroom, Left: left, ClosesAt: r.ClosesAt})
		}
	}
	return out, nil
}
