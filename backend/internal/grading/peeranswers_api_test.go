package grading_test

import (
	"context"
	"testing"

	"github.com/nadun96/quizplatform/internal/grading"
	"github.com/nadun96/quizplatform/internal/poll"
)

type answersView struct {
	Round     grading.Round
	Targets   []grading.RoundTarget
	Questions []struct {
		ID, Text, Type string
		Marks          float64
	}
}

// D-208: classmates review single answers. The teacher picks questions; each
// student reviews one classmate's answer to each; the answer's owner sees its
// reviews with the question; a separate round counts the sum of the answers.
func TestPeerAnswers(t *testing.T) {
	f := newReportFx(t)
	ana, ben, cai := f.student(t), f.student(t), f.student(t)
	quizID := f.quiz(t, "Essay")
	sess := f.sessionOf(t, quizID, ana, ben, cai)
	url := "/api/teacher/peer-review/session/" + sess + "?form=answers"

	var v answersView
	f.teacher.Call("GET", url, nil, 200, &v)
	if len(v.Questions) != 2 || v.Questions[0].Text != "Q1?" || v.Round.Form != "answers" {
		t.Fatalf("questions = %+v", v)
	}
	q1 := v.Questions[0].ID
	in := map[string]any{"criteria": []map[string]any{{"id": "q", "name": "Answer", "max": 2}}, "combine": "average", "release": "immediate", "counts": "separate",
		"reviews_each": 1, "reviewers": "takers", "questions": []string{}}
	f.teacher.Call("PUT", url, in, 422, nil)
	in["questions"] = []string{"00000000-0000-0000-0000-000000000001"}
	f.teacher.Call("PUT", url, in, 422, nil)
	in["questions"] = []string{q1}
	var r grading.Round
	f.teacher.Call("PUT", url, in, 200, &r)
	if len(r.Questions) != 1 || r.Form != "answers" {
		t.Fatalf("saved %+v", r)
	}
	// The work round of the same session is another round.
	var w grading.Round
	f.teacher.Call("PUT", "/api/teacher/peer-review/session/"+sess, map[string]any{"criteria": in["criteria"], "combine": "average", "release": "immediate",
		"counts": "feedback", "reviews_each": 1, "reviewers": "takers"}, 200, &w)
	if w.ID == r.ID || w.Form != "work" {
		t.Fatalf("work round %+v", w)
	}

	var mine struct {
		ToReview []struct {
			TargetID string `json:"target_id"`
			Label    string
		} `json:"to_review"`
		Received *struct {
			Count   int
			Mark    float64
			Reviews []grading.PeerReview
		}
	}
	ana.Call("GET", "/api/my/peer-rounds/"+r.ID, nil, 200, &mine)
	if len(mine.ToReview) != 1 || mine.ToReview[0].Label != "Answer 1" {
		t.Fatalf("Ana's = %+v", mine)
	}
	target := mine.ToReview[0].TargetID
	var work struct {
		Answers []struct{ Question struct{ Text string } }
	}
	ana.Call("GET", "/api/my/peer-rounds/"+r.ID+"/targets/"+target, nil, 200, &work)
	if len(work.Answers) != 1 || work.Answers[0].Question.Text != "Q1?" {
		t.Fatalf("work = %+v", work)
	}
	ana.Call("PUT", "/api/my/peer-rounds/"+r.ID+"/targets/"+target, map[string]any{"scores": map[string]float64{"q": 1.5}}, 204, nil)

	// Whose answer it was: they see the review, about Q1.
	var owner string
	if err := f.e.Pool.QueryRow(context.Background(), `SELECT a.user_id::text FROM grading.peer_allocations pa JOIN live.attempts a ON a.id = pa.source_id
		WHERE pa.round_id = $1 AND pa.target_id = $2`, r.ID, target).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	who := ben
	if owner == cai.User.ID {
		who = cai
	}
	mine.Received = nil
	who.Call("GET", "/api/my/peer-rounds/"+r.ID, nil, 200, &mine)
	if mine.Received == nil || mine.Received.Count != 1 || mine.Received.Reviews[0].About != "Q1?" {
		t.Fatalf("owner sees %+v", mine.Received)
	}

	var rep grading.ClassReport
	f.teacher.Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/class-report", nil, 200, &rep)
	for _, s := range rep.Students {
		m, ok := s.Marks["peer:"+r.ID]
		if s.UserID == owner && (!ok || m.Pct != 75) {
			t.Fatalf("report %+v", m)
		}
	}
}

// D-208: a poll in a course, with names, can be peer reviewed: whole
// submissions or single answers.
func TestPeerPoll(t *testing.T) {
	f := newReportFx(t)
	ana, ben := f.student(t), f.student(t)
	var p poll.Poll
	f.teacher.Call("POST", "/api/teacher/polls", map[string]any{"title": "Ideas", "classroom_id": f.class.ID, "settings": map[string]any{"identity": "identified", "audience": "classroom", "pacing": "self", "show_results": "live"}}, 201, &p)
	var q poll.Question
	f.teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/questions", map[string]any{"type": "SINGLE", "text": "Which?", "body": map[string]any{"options": []map[string]any{{"id": "o1", "text": "A"}, {"id": "o2", "text": "B"}}}}, 201, &q)
	f.teacher.Call("POST", "/api/teacher/polls/"+p.ID+"/status", map[string]string{"status": "open"}, 200, nil)
	for _, s := range []interface {
		Call(string, string, any, int, any)
	}{ana, ben} {
		s.Call("POST", "/api/polls/"+p.JoinCode+"/join", map[string]bool{"identify": true}, 200, nil)
		s.Call("PUT", "/api/polls/"+p.JoinCode+"/answers/"+q.ID, map[string]any{"value": map[string]any{"selected": []string{"o1"}}}, 200, nil)
	}
	var r grading.Round
	f.teacher.Call("PUT", "/api/teacher/peer-review/poll/"+p.ID+"?form=answers", map[string]any{"criteria": []map[string]any{{"id": "q", "name": "Idea", "max": 5}},
		"combine": "average", "release": "immediate", "counts": "feedback", "reviews_each": 0, "reviewers": "takers", "questions": []string{q.ID}}, 200, &r)
	var mine struct {
		ToReview []struct {
			TargetID string `json:"target_id"`
		} `json:"to_review"`
	}
	ana.Call("GET", "/api/my/peer-rounds/"+r.ID, nil, 200, &mine)
	if len(mine.ToReview) != 1 {
		t.Fatalf("Ana's = %+v", mine)
	}
	var work struct {
		Answers []struct {
			Question struct{ Text string }
			Response map[string]any
		}
	}
	ana.Call("GET", "/api/my/peer-rounds/"+r.ID+"/targets/"+mine.ToReview[0].TargetID, nil, 200, &work)
	if len(work.Answers) != 1 || work.Answers[0].Question.Text != "Which?" || work.Answers[0].Response == nil {
		t.Fatalf("work = %+v", work)
	}
	ana.Call("PUT", "/api/my/peer-rounds/"+r.ID+"/targets/"+mine.ToReview[0].TargetID, map[string]any{"scores": map[string]float64{"q": 4}}, 204, nil)

	// An anonymous poll can't be.
	var anon poll.Poll
	f.teacher.Call("POST", "/api/teacher/polls", map[string]any{"title": "Mood", "classroom_id": f.class.ID}, 201, &anon)
	f.teacher.Call("GET", "/api/teacher/peer-review/poll/"+anon.ID, nil, 409, nil)
}
