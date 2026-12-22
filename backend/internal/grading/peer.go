package grading

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// Peer-reviewed assessments (D-174). On a group presentation task the
// teacher sets criteria, each with its most marks; classmates outside a
// group score its presentation on them, with a comment, once it has been
// presented (or while it is on the screen). A presentation's peer mark is
// the reviewers' marks combined as a total, an average, or a percentage of
// the most marks. The teacher sees everything; students see their group's
// reviews as the teacher decides: with or without reviewers' names, each
// criterion or only the total, with or without comments, and straight away,
// once presented, or when the teacher releases them. Peer marks count in the
// class report as their own item for each member of the group.

const (
	KindPeer = "peer"

	CombineSum     = "sum"
	CombineAverage = "average"
	CombinePercent = "percent"
)

// Criterion is one thing a presentation is marked on.
type Criterion struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Max  float64 `json:"max"`
}

// PeerConfig is a task's peer review; no criteria means none.
type PeerConfig struct {
	Criteria     []Criterion `json:"criteria"`
	Combine      string      `json:"combine"`
	ShowNames    bool        `json:"show_names"`
	PerCriterion bool        `json:"per_criterion"`
	ShowComments bool        `json:"show_comments"`
	Release      string      `json:"release"` // immediate, presented or manual
	ReleasedAt   *time.Time  `json:"released_at"`
}

// MaxTotal is the most marks one reviewer can give.
func (c PeerConfig) MaxTotal() float64 {
	t := 0.0
	for _, x := range c.Criteria {
		t += x.Max
	}
	return t
}

// Combined is a presentation's peer mark from its reviewers' totals, and
// what it is out of.
func (c PeerConfig) Combined(totals []float64) (mark, outOf float64) {
	max := c.MaxTotal()
	if len(totals) == 0 || max == 0 {
		return 0, max
	}
	sum := 0.0
	for _, t := range totals {
		sum += t
	}
	avg := sum / float64(len(totals))
	switch c.Combine {
	case CombineSum:
		return round(sum, 2), max * float64(len(totals))
	case CombinePercent:
		return round(100*avg/max, 2), 100
	}
	return round(avg, 2), max
}

func defaultPeer() PeerConfig {
	return PeerConfig{Criteria: []Criterion{}, Combine: CombineAverage, PerCriterion: true, ShowComments: true, Release: "presented"}
}

func (s *Service) peerConfig(ctx context.Context, taskID string) (PeerConfig, error) {
	c := defaultPeer()
	var raw []byte
	// A presentation task's review is the work round with the task's id (D-207).
	err := s.pool.QueryRow(ctx, `SELECT criteria, combine, show_names, per_criterion, show_comments, release, released_at FROM grading.peer_rounds WHERE id::text = $1 AND kind = 'presentation'`, taskID).
		Scan(&raw, &c.Combine, &c.ShowNames, &c.PerCriterion, &c.ShowComments, &c.Release, &c.ReleasedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(raw, &c.Criteria); err != nil {
		return c, err
	}
	if c.Criteria == nil {
		c.Criteria = []Criterion{}
	}
	return c, nil
}

// PeerConfigOf is a task's peer review, for its teachers.
func (s *Service) PeerConfigOf(ctx context.Context, teacherID, taskID string) (PeerConfig, error) {
	if _, err := s.teacherTask(ctx, teacherID, taskID); err != nil {
		return PeerConfig{}, err
	}
	return s.peerConfig(ctx, taskID)
}

// SetPeerConfig saves it; criteria keep their ids so scores stay with them.
func (s *Service) SetPeerConfig(ctx context.Context, teacherID, taskID string, in PeerConfig) (PeerConfig, error) {
	if _, err := s.teacherTask(ctx, teacherID, taskID); err != nil {
		return in, err
	}
	bad := map[string]string{}
	in.Criteria = checkCriteria(in.Criteria, bad)
	if in.Combine != CombineSum && in.Combine != CombineAverage && in.Combine != CombinePercent {
		bad["combine"] = "sum, average or percent"
	}
	if in.Release != "immediate" && in.Release != "presented" && in.Release != "manual" {
		bad["release"] = "immediate, presented or manual"
	}
	if len(bad) > 0 {
		return in, httpx.Invalid(bad)
	}
	raw, _ := json.Marshal(in.Criteria)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO grading.peer_rounds (id, classroom_id, kind, item_id, form, criteria, reviews_each, reviewers, combine,
				show_names, per_criterion, show_comments, release, released_at, counts)
			SELECT t.id, t.classroom_id, 'presentation', t.id, 'work', $2, 0, 'course', $3, $4, $5, $6, $7, $8, 'separate' FROM grading.pres_tasks t WHERE t.id = $1
			ON CONFLICT (id) DO UPDATE SET criteria = $2, combine = $3, show_names = $4, per_criterion = $5, show_comments = $6, release = $7,
				released_at = $8, updated_at = now()`,
			taskID, raw, in.Combine, in.ShowNames, in.PerCriterion, in.ShowComments, in.Release, in.ReleasedAt); err != nil {
			return err
		}
		if err := retotal(ctx, tx, taskID, raw); err != nil {
			return err
		}
		return audit.Log(ctx, tx, teacherID, "peer_review_set", "pres_task", taskID, in)
	})
	if err != nil {
		return in, err
	}
	return s.peerConfig(ctx, taskID)
}

// checkCriteria trims and checks a peer review's criteria, giving new ones an
// id; problems go into bad.
func checkCriteria(list []Criterion, bad map[string]string) []Criterion {
	if len(list) > 20 {
		bad["criteria"] = "at most 20 criteria"
	}
	seen := map[string]bool{}
	for i := range list {
		c := &list[i]
		c.Name = strings.TrimSpace(c.Name)
		c.ID = strings.TrimSpace(c.ID)
		if c.ID == "" {
			c.ID = fmt.Sprintf("c%d", time.Now().UnixNano()%1e9+int64(i))
		}
		switch {
		case c.Name == "" || utf8.RuneCountInString(c.Name) > 100:
			bad[fmt.Sprintf("criteria.%d.name", i)] = "a name of at most 100 characters"
		case c.Max <= 0 || c.Max > 1000 || c.Max != round(c.Max, 2):
			bad[fmt.Sprintf("criteria.%d.max", i)] = "more than 0 and at most 1000"
		case seen[c.ID]:
			bad[fmt.Sprintf("criteria.%d", i)] = "twice"
		}
		seen[c.ID] = true
	}
	if list == nil {
		list = []Criterion{}
	}
	return list
}

// PeerReview is one reviewer's marks for a presentation.
type PeerReview struct {
	ID         string             `json:"id,omitempty"` // the allocation, for the teacher (D-207)
	Excluded   bool               `json:"excluded,omitempty"`
	About      string             `json:"about,omitempty"`    // the question, in answer review (D-208)
	Reviewer   string             `json:"reviewer,omitempty"` // a name, when it may be shown
	ReviewerID string             `json:"reviewer_id,omitempty"`
	Scores     map[string]float64 `json:"scores,omitempty"`
	Total      float64            `json:"total"`
	Comment    string             `json:"comment,omitempty"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

// PeerResult is a presentation's peer marks.
type PeerResult struct {
	SubmissionID string       `json:"submission_id"`
	GroupID      string       `json:"group_id"`
	Group        string       `json:"group"`
	Title        string       `json:"title"`
	Presented    bool         `json:"presented"`
	Reviews      []PeerReview `json:"reviews"`
	Count        int          `json:"count"`
	Mark         float64      `json:"mark"`
	OutOf        float64      `json:"out_of"`
}

func (s *Service) reviewsOf(ctx context.Context, taskID, submissionID string) ([]PeerReview, error) {
	return s.marksOn(ctx, taskID, submissionID, false)
}

// marksOn are the reviews of a target, oldest first; excluded ones only when asked.
func (s *Service) marksOn(ctx context.Context, roundID, targetID string, excluded bool) ([]PeerReview, error) {
	rows, err := s.pool.Query(ctx, `SELECT m.allocation_id::text, coalesce(u.name, ''), a.reviewer_id::text, m.scores, m.total::float8, m.comment, m.excluded, m.updated_at
		FROM grading.peer_allocations a JOIN grading.peer_marks m ON m.allocation_id = a.id LEFT JOIN auth.users u ON u.id = a.reviewer_id
		WHERE a.round_id::text = $1 AND a.target_id::text = $2 AND ($3 OR NOT m.excluded) ORDER BY m.created_at`, roundID, targetID, excluded)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PeerReview, error) {
		var p PeerReview
		var raw []byte
		if err := r.Scan(&p.ID, &p.Reviewer, &p.ReviewerID, &raw, &p.Total, &p.Comment, &p.Excluded, &p.UpdatedAt); err != nil {
			return p, err
		}
		return p, json.Unmarshal(raw, &p.Scores)
	})
}

// retotal makes every review's total follow the round's criteria: scores on a
// removed criterion no longer count.
func retotal(ctx context.Context, tx pgx.Tx, roundID string, criteria []byte) error {
	_, err := tx.Exec(ctx, `UPDATE grading.peer_marks m SET total = coalesce((SELECT sum(least((m.scores->>(c->>'id'))::numeric, (c->>'max')::numeric))
			FROM jsonb_array_elements($2::jsonb) c WHERE m.scores ? (c->>'id')), 0)
		FROM grading.peer_allocations a WHERE a.id = m.allocation_id AND a.round_id::text = $1`, roundID, criteria)
	return err
}

// saveMark keeps a reviewer's marks for a target, making the allocation when
// the round lets everyone review everything.
func saveMark(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, roundID, reviewerID string, t target, scores map[string]float64, total float64, comment string) error {
	raw, _ := json.Marshal(scores)
	return q.QueryRow(ctx, `WITH a AS (
			INSERT INTO grading.peer_allocations (round_id, reviewer_id, target_kind, target_id, source_id, question_id)
			VALUES ($1, $2, $3, $4, nullif($8, '')::uuid, nullif($9, '')::uuid)
			ON CONFLICT (round_id, reviewer_id, target_id) DO UPDATE SET target_kind = EXCLUDED.target_kind RETURNING id)
		INSERT INTO grading.peer_marks (allocation_id, scores, total, comment) SELECT id, $5, $6, $7 FROM a
		ON CONFLICT (allocation_id) DO UPDATE SET scores = $5, total = $6, comment = $7, updated_at = now() RETURNING allocation_id`,
		roundID, reviewerID, t.Kind, t.ID, raw, round(total, 2), comment, t.Source, t.Question).Scan(new(string))
}

func (s *Service) result(ctx context.Context, c PeerConfig, x GroupPres) (PeerResult, error) {
	res := PeerResult{SubmissionID: x.ID, GroupID: x.GroupID, Group: x.Group, Title: x.Title, Presented: x.PresentedAt != nil}
	reviews, err := s.reviewsOf(ctx, x.TaskID, x.ID)
	if err != nil {
		return res, err
	}
	totals := make([]float64, len(reviews))
	for i, r := range reviews {
		totals[i] = r.Total
	}
	res.Reviews, res.Count = reviews, len(reviews)
	res.Mark, res.OutOf = c.Combined(totals)
	return res, nil
}

// PeerResults are every group's peer marks on a task, for its teachers.
func (s *Service) PeerResults(ctx context.Context, teacherID, taskID string) ([]PeerResult, error) {
	if _, err := s.teacherTask(ctx, teacherID, taskID); err != nil {
		return nil, err
	}
	c, err := s.peerConfig(ctx, taskID)
	if err != nil {
		return nil, err
	}
	return s.peerResults(ctx, c, taskID)
}

func (s *Service) peerResults(ctx context.Context, c PeerConfig, taskID string) ([]PeerResult, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+groupPresCols+groupPresFrom+` WHERE x.task_id::text = $1 ORDER BY c.position, lower(c.name)`, taskID)
	if err != nil {
		return nil, err
	}
	subs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (GroupPres, error) { return scanGroupPres(r) })
	if err != nil {
		return nil, err
	}
	out := []PeerResult{}
	for _, x := range subs {
		r, err := s.result(ctx, c, x)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// PeerInput is a reviewer's marks.
type PeerInput struct {
	Scores  map[string]float64 `json:"scores"`
	Comment string             `json:"comment"`
}

// Review saves a classmate's marks for a presentation: not their own group's,
// and once it has been presented or while it is on the screen.
func (s *Service) Review(ctx context.Context, userID, submissionID string, in PeerInput) error {
	x, err := s.groupPres(ctx, submissionID)
	if err != nil {
		return err
	}
	t, err := s.presTask(ctx, x.TaskID)
	if err != nil {
		return err
	}
	m, err := s.memberOf(ctx, userID, t.ClassroomID)
	if err != nil {
		return err
	}
	c, err := s.peerConfig(ctx, t.ID)
	if err != nil {
		return err
	}
	if len(c.Criteria) == 0 {
		return httpx.NewError(http.StatusConflict, "no_peer_review", "this task isn't peer reviewed")
	}
	if _, own := m.groups[x.GroupID]; own {
		return httpx.NewError(http.StatusForbidden, "own_presentation", "you can't review your own group's presentation")
	}
	var onStage bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM grading.pres_stage WHERE submission_id = $1)`, x.ID).Scan(&onStage); err != nil {
		return err
	}
	if x.PresentedAt == nil && !onStage {
		return httpx.Conflict("it hasn't been presented yet")
	}
	in.Comment = strings.TrimSpace(in.Comment)
	bad := map[string]string{}
	total := 0.0
	clean := map[string]float64{}
	for _, cr := range c.Criteria {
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
		return httpx.Invalid(bad)
	}
	return saveMark(ctx, s.pool, t.ID, userID, target{peerTarget: peerTarget{ID: x.ID}, Kind: "submission"}, clean, total, in.Comment)
}

// MyPeer is a student's side of a task's peer review: what to review, and
// their group's results as the teacher lets them see.
type MyPeer struct {
	Config   PeerConfig     `json:"config"`
	ToReview []PeerToReview `json:"to_review"`
	Mine     []PeerResult   `json:"mine"`
}

// PeerToReview is another group's presentation, and this student's marks for it.
type PeerToReview struct {
	SubmissionID string      `json:"submission_id"`
	Group        string      `json:"group"`
	Title        string      `json:"title"`
	Open         bool        `json:"open"` // presented or on the screen
	Mine         *PeerReview `json:"mine"`
}

// released says whether students may see a presentation's reviews now.
func (c PeerConfig) released(presented bool) bool {
	switch c.Release {
	case "immediate":
		return true
	case "presented":
		return presented
	}
	return c.ReleasedAt != nil
}

// MyPeerOf is a student's view of a task's peer review.
func (s *Service) MyPeerOf(ctx context.Context, userID, taskID string) (MyPeer, error) {
	v := MyPeer{ToReview: []PeerToReview{}, Mine: []PeerResult{}}
	t, err := s.presTask(ctx, taskID)
	if err != nil {
		return v, err
	}
	m, err := s.memberOf(ctx, userID, t.ClassroomID)
	if err != nil {
		return v, err
	}
	if v.Config, err = s.peerConfig(ctx, taskID); err != nil {
		return v, err
	}
	if len(v.Config.Criteria) == 0 {
		return v, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT `+groupPresCols+`, EXISTS (SELECT 1 FROM grading.pres_stage st WHERE st.submission_id = x.id)`+groupPresFrom+`
		WHERE x.task_id::text = $1 AND x.ready OR x.task_id::text = $1 AND x.files_removed ORDER BY c.position, lower(c.name)`, taskID)
	if err != nil {
		return v, err
	}
	type row struct {
		x       GroupPres
		onStage bool
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		err := r.Scan(&x.x.ID, &x.x.TaskID, &x.x.GroupID, &x.x.Group, &x.x.Title, &x.x.FileName, &x.x.Slides, &x.x.Ready, &x.x.FilesRemoved, &x.x.Allowed, &x.x.UploadedBy,
			&x.x.PresentedAt, &x.x.Mark, &x.x.Comment, &x.x.UpdatedAt, &x.x.Rating, &x.x.Ratings, &x.onStage)
		return x, err
	})
	if err != nil {
		return v, err
	}
	for _, r := range list {
		if _, own := m.groups[r.x.GroupID]; own {
			res, err := s.result(ctx, v.Config, r.x)
			if err != nil {
				return v, err
			}
			if !v.Config.released(res.Presented) {
				res.Reviews, res.Mark = []PeerReview{}, 0
			} else {
				for i := range res.Reviews {
					rv := &res.Reviews[i]
					rv.ReviewerID, rv.ID = "", ""
					if !v.Config.ShowNames {
						rv.Reviewer = ""
					}
					if !v.Config.PerCriterion {
						rv.Scores = nil
					}
					if !v.Config.ShowComments {
						rv.Comment = ""
					}
				}
			}
			v.Mine = append(v.Mine, res)
			continue
		}
		tr := PeerToReview{SubmissionID: r.x.ID, Group: r.x.Group, Title: r.x.Title, Open: r.x.PresentedAt != nil || r.onStage}
		reviews, err := s.marksOn(ctx, taskID, r.x.ID, true)
		if err != nil {
			return v, err
		}
		for i := range reviews {
			if reviews[i].ReviewerID == userID {
				mine := reviews[i]
				mine.ID = ""
				tr.Mine = &mine
			}
		}
		v.ToReview = append(v.ToReview, tr)
	}
	return v, nil
}

func (s *Service) peerRoutes(r chi.Router) {
	r.Method("GET", "/presentation-tasks/{id}/peer-review", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		c, err := s.PeerConfigOf(r.Context(), uid(r), chi.URLParam(r, "id"))
		if err != nil {
			return err
		}
		res, err := s.PeerResults(r.Context(), uid(r), chi.URLParam(r, "id"))
		return jsonOr(w, http.StatusOK, map[string]any{"config": c, "results": res}, err)
	}))
	r.Method("PUT", "/presentation-tasks/{id}/peer-review", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in PeerConfig
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		c, err := s.SetPeerConfig(r.Context(), uid(r), chi.URLParam(r, "id"), in)
		return jsonOr(w, http.StatusOK, c, err)
	}))
}

func (s *Service) myPeerRoutes(r chi.Router) {
	r.Method("GET", "/my/presentation-tasks/{id}/peer-review", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		v, err := s.MyPeerOf(r.Context(), uid(r), chi.URLParam(r, "id"))
		return jsonOr(w, http.StatusOK, v, err)
	}))
	r.Method("PUT", "/my/group-presentations/{id}/peer-review", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		var in PeerInput
		if err := httpx.Decode(w, r, &in); err != nil {
			return err
		}
		return done(w, s.Review(r.Context(), uid(r), chi.URLParam(r, "id"), in))
	}))
}
