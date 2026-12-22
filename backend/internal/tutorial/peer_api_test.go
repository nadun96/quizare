package tutorial_test

import (
	"encoding/json"
	"testing"

	"github.com/nadun96/quizplatform/internal/grading"
)

// D-207: classmates review a finished tutorial run, seeing its questions and
// answers; with a second try, the newest run is what is reviewed.
func TestTutorialPeerReview(t *testing.T) {
	f := setup(t)
	tu, qs := f.oneQuestion(t, map[string]any{"tries": 2})
	ana, ben := f.student(t), f.student(t)
	work(t, ana, tu.ID, qs, 1)
	work(t, ben, tu.ID, qs, 2)
	var r grading.Round
	f.teacher.Call("PUT", "/api/teacher/peer-review/tutorial/"+tu.ID, map[string]any{"criteria": []map[string]any{{"id": "q", "name": "Quality", "max": 5}},
		"combine": "average", "release": "immediate", "counts": "feedback", "reviews_each": 0, "reviewers": "takers"}, 200, &r)
	var mine struct {
		ToReview []struct {
			TargetID string `json:"target_id"`
			Label    string
		} `json:"to_review"`
	}
	ana.Call("GET", "/api/my/peer-rounds/"+r.ID, nil, 200, &mine)
	if len(mine.ToReview) != 1 || mine.ToReview[0].Label != "Classmate 1" {
		t.Fatalf("Ana's = %+v", mine)
	}
	var w struct {
		Answers []struct {
			Question struct{ Text string }
			Response json.RawMessage
		}
	}
	ana.Call("GET", "/api/my/peer-rounds/"+r.ID+"/targets/"+mine.ToReview[0].TargetID, nil, 200, &w)
	if len(w.Answers) != 2 || w.Answers[0].Question.Text == "" || string(w.Answers[0].Response) == "null" {
		t.Fatalf("work = %+v", w)
	}
	ana.Call("PUT", "/api/my/peer-rounds/"+r.ID+"/targets/"+mine.ToReview[0].TargetID, map[string]any{"scores": map[string]float64{"q": 4}}, 204, nil)

	// Ben starts again: his new run isn't finished, so there is nothing of his to review.
	ben.Call("POST", "/api/tutorials/"+tu.ID+"/retry", nil, 200, nil)
	mine.ToReview = nil
	ana.Call("GET", "/api/my/peer-rounds/"+r.ID, nil, 200, &mine)
	if len(mine.ToReview) != 0 {
		t.Fatalf("after Ben's retry: %+v", mine)
	}
}
