package grading_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/nadun96/quizplatform/internal/app/apptest"
	"github.com/nadun96/quizplatform/internal/auth"
	"github.com/nadun96/quizplatform/internal/grading"
)

type myRound struct {
	Round struct {
		ID       string
		Title    string
		Open     bool
		Criteria []grading.Criterion
	}
	ToReview []struct {
		TargetID string `json:"target_id"`
		Label    string
		Done     bool
		Mine     *grading.PeerReview
	} `json:"to_review"`
	Received *struct {
		Released bool
		Count    int
		Mark     float64
		Reviews  []grading.PeerReview
	}
}

// noNames fails if any of the people's names or ids are in the body.
func noNames(t *testing.T, body []byte, people ...*apptest.Client) {
	t.Helper()
	for _, p := range people {
		if strings.Contains(string(body), `"`+p.User.Name+`"`) || strings.Contains(string(body), p.User.ID) {
			t.Fatalf("%s shows in %s", p.User.Name, body)
		}
	}
}

// D-207: students review the work they were given, anonymously, while the
// round is open; they see the reviews of their own work once released.
func TestPeerStudent(t *testing.T) {
	f := newReportFx(t)
	ana, ben, cai, dee := f.student(t), f.student(t), f.student(t), f.student(t)
	quizID := f.quiz(t, "Essay")
	sess := f.sessionOf(t, quizID, ana, ben, cai)
	url := "/api/teacher/peer-review/session/" + sess
	now := time.Now()
	in := map[string]any{"criteria": []map[string]any{{"id": "q", "name": "Quality", "max": 10}}, "combine": "average", "release": "closed", "counts": "separate",
		"reviews_each": 2, "reviewers": "takers", "opens_at": now.Add(-time.Hour), "closes_at": now.Add(time.Hour), "per_criterion": true, "show_comments": true}
	var r grading.Round
	f.teacher.Call("PUT", url, in, 200, &r)
	var tv roundView
	f.teacher.Call("GET", url, nil, 200, &tv)
	attemptOf := map[string]string{}
	for _, tg := range tv.Targets {
		attemptOf[tg.Label] = tg.TargetID
	}
	mine := "/api/my/peer-rounds/" + r.ID

	// Ana's two, anonymous.
	code, body := ana.Do("GET", mine, nil)
	var v myRound
	if code != 200 || json.Unmarshal(body, &v) != nil || len(v.ToReview) != 2 || v.ToReview[0].Label != "Classmate 1" || v.ToReview[1].Label != "Classmate 2" || !v.Round.Open || v.Round.Title != "Essay" {
		t.Fatalf("Ana's: %d %s", code, body)
	}
	noNames(t, body, ben, cai)
	first := v.ToReview[0].TargetID
	code, body = ana.Do("GET", mine+"/targets/"+first, nil)
	var work struct {
		Label   string
		Answers []struct {
			Question struct{ Text string }
			Response json.RawMessage
		}
	}
	if code != 200 || json.Unmarshal(body, &work) != nil || len(work.Answers) != 2 || work.Answers[0].Question.Text != "Q1?" || len(work.Answers[0].Response) < 5 {
		t.Fatalf("work: %d %s", code, body)
	}
	noNames(t, body, ben, cai)

	// Saving: checked, her own refused, changeable while open.
	ana.Call("PUT", mine+"/targets/"+first, map[string]any{"scores": map[string]float64{"q": 11}}, 422, nil)
	ana.Call("PUT", mine+"/targets/"+attemptOf[ana.User.Name], map[string]any{"scores": map[string]float64{"q": 5}}, 403, nil)
	ana.Call("PUT", mine+"/targets/"+first, map[string]any{"scores": map[string]float64{"q": 4}, "comment": "Short"}, 204, nil)
	ana.Call("PUT", mine+"/targets/"+first, map[string]any{"scores": map[string]float64{"q": 6}, "comment": "Good"}, 204, nil)
	v = myRound{}
	ana.Call("GET", mine, nil, 200, &v)
	if !v.ToReview[0].Done || v.ToReview[0].Mine == nil || v.ToReview[0].Mine.Total != 6 || v.ToReview[1].Done {
		t.Fatalf("after: %+v", v.ToReview)
	}

	// Dee didn't take it: nothing to review. Someone outside the course: nothing at all.
	v = myRound{}
	dee.Call("GET", mine, nil, 200, &v)
	if len(v.ToReview) != 0 {
		t.Fatalf("Dee: %+v", v.ToReview)
	}
	dee.Call("PUT", mine+"/targets/"+first, map[string]any{"scores": map[string]float64{"q": 5}}, 404, nil)
	f.e.NewUser(auth.RoleStudent).Call("GET", mine, nil, 404, nil)

	// What Ana reviewed: its owner sees nothing until release, then no names.
	owner := map[string]*apptest.Client{attemptOf[ben.User.Name]: ben, attemptOf[cai.User.Name]: cai}[first]
	v = myRound{}
	owner.Call("GET", mine, nil, 200, &v)
	if v.Received == nil || v.Received.Released || len(v.Received.Reviews) != 0 {
		t.Fatalf("before release: %+v", v.Received)
	}
	in["release"], in["released_at"] = "manual", now
	f.teacher.Call("PUT", url, in, 200, nil)
	code, body = owner.Do("GET", mine, nil)
	v = myRound{}
	if json.Unmarshal(body, &v) != nil || !v.Received.Released || v.Received.Count != 1 || v.Received.Mark != 6 || v.Received.Reviews[0].Comment != "Good" {
		t.Fatalf("released: %s", body)
	}
	noNames(t, body, ana)

	// Owed: what's left for Ana.
	owed, err := f.e.App.Grading.Owed(context.Background(), ana.User.ID, f.class.ID)
	if err != nil || len(owed) != 1 || owed[0].RoundID != r.ID || owed[0].Left != 1 {
		t.Fatalf("owed %+v %v", owed, err)
	}

	// Left out by the teacher: gone from the owner's view.
	var alloc string
	f.e.Pool.QueryRow(context.Background(), `SELECT id::text FROM grading.peer_allocations WHERE round_id = $1 AND reviewer_id = $2 AND target_id = $3`, r.ID, ana.User.ID, first).Scan(&alloc)
	f.teacher.Call("PUT", "/api/teacher/peer-marks/"+alloc+"/excluded", map[string]any{"excluded": true}, 204, nil)
	v = myRound{}
	owner.Call("GET", mine, nil, 200, &v)
	if v.Received.Count != 0 || len(v.Received.Reviews) != 0 {
		t.Fatalf("excluded: %+v", v.Received)
	}

	// Closed: no more reviews.
	in["opens_at"], in["closes_at"] = now.Add(-2*time.Hour), now.Add(-time.Minute)
	f.teacher.Call("PUT", url, in, 200, nil)
	ana.Call("PUT", mine+"/targets/"+v.ToReview[0].TargetID, map[string]any{"scores": map[string]float64{"q": 5}}, 409, nil)
}
