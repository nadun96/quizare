package grading_test

import (
	"testing"

	"github.com/nadun96/quizplatform/internal/grading"
)

// D-174: a peer-reviewed presentation task. The teacher sets criteria;
// classmates outside a group score its presentation once presented; marks
// combine as the teacher says; students see what the teacher allows; the
// marks count in the class report for the group's members.
func TestPeerReview(t *testing.T) {
	f := newReportFx(t)
	amaya, ben, chen, dev := f.student(t), f.student(t), f.student(t), f.student(t)
	f.classGroup(t, "Lions", amaya, ben)
	f.classGroup(t, "Tigers", chen)
	lions := f.groupID(t, "Lions")
	var task grading.PresTask
	f.teacher.Call("POST", "/api/teacher/classrooms/"+f.class.ID+"/presentation-tasks", map[string]any{"title": "Talks"}, 201, &task)
	peerURL := "/api/teacher/presentation-tasks/" + task.ID + "/peer-review"

	// Criteria, checked.
	f.teacher.Call("PUT", peerURL, map[string]any{"criteria": []map[string]any{{"name": "", "max": 5}}, "combine": "average", "release": "presented"}, 422, nil)
	f.teacher.Call("PUT", peerURL, map[string]any{"criteria": []map[string]any{{"name": "Clarity", "max": 5}}, "combine": "median", "release": "presented"}, 422, nil)
	var cfg grading.PeerConfig
	f.teacher.Call("PUT", peerURL, map[string]any{"criteria": []map[string]any{{"id": "clarity", "name": "Clarity", "max": 5}, {"id": "content", "name": "Content", "max": 10}},
		"combine": "average", "release": "presented", "per_criterion": true, "show_comments": true}, 200, &cfg)
	if len(cfg.Criteria) != 2 || cfg.MaxTotal() != 15 {
		t.Fatalf("config = %+v", cfg)
	}

	// The Lions upload and present.
	var x grading.GroupPres
	amaya.Call("POST", "/api/my/presentation-tasks/"+task.ID+"/presentations", map[string]any{"group_id": lions, "file_name": "talk.pdf", "slides": 1}, 201, &x)
	putPresSlide(t, amaya, x.ID, 1, 204)
	amaya.Call("POST", "/api/my/group-presentations/"+x.ID+"/finish", nil, 200, nil)
	review := "/api/my/group-presentations/" + x.ID + "/peer-review"
	good := map[string]any{"scores": map[string]float64{"clarity": 4, "content": 8}, "comment": "Clear slides"}
	chen.Call("PUT", review, good, 409, nil) // not presented yet
	f.teacher.Call("POST", "/api/teacher/group-presentations/"+x.ID+"/show", nil, 204, nil)

	// Reviews: not one's own group; every criterion within its marks.
	ben.Call("PUT", review, good, 403, nil)
	chen.Call("PUT", review, map[string]any{"scores": map[string]float64{"clarity": 6, "content": 8}}, 422, nil)
	chen.Call("PUT", review, map[string]any{"scores": map[string]float64{"clarity": 4}}, 422, nil)
	chen.Call("PUT", review, good, 204, nil)
	dev.Call("PUT", review, map[string]any{"scores": map[string]float64{"clarity": 2, "content": 4}, "comment": "Too fast"}, 204, nil)

	// The teacher sees everyone, combined as an average: (12 + 6) / 2 = 9 of 15.
	var out struct {
		Config  grading.PeerConfig
		Results []grading.PeerResult
	}
	f.teacher.Call("GET", peerURL, nil, 200, &out)
	if len(out.Results) != 1 || out.Results[0].Count != 2 || out.Results[0].Mark != 9 || out.Results[0].OutOf != 15 || out.Results[0].Reviews[0].Reviewer == "" {
		t.Fatalf("results = %+v", out.Results)
	}

	// Amaya sees her group's reviews, anonymous, with criteria and comments.
	var mine grading.MyPeer
	amaya.Call("GET", "/api/my/presentation-tasks/"+task.ID+"/peer-review", nil, 200, &mine)
	if len(mine.Mine) != 1 || mine.Mine[0].Mark != 9 || len(mine.Mine[0].Reviews) != 2 {
		t.Fatalf("Amaya's = %+v", mine.Mine)
	}
	if r := mine.Mine[0].Reviews[0]; r.Reviewer != "" || r.Scores == nil || r.Comment == "" {
		t.Fatalf("Amaya sees %+v", r)
	}
	// Chen has his own review of it to change.
	var his grading.MyPeer
	chen.Call("GET", "/api/my/presentation-tasks/"+task.ID+"/peer-review", nil, 200, &his)
	if len(his.ToReview) != 1 || his.ToReview[0].Mine == nil || his.ToReview[0].Mine.Total != 12 || !his.ToReview[0].Open {
		t.Fatalf("Chen's = %+v", his.ToReview)
	}

	// Shown as a percentage, names on, comments off, released only by hand.
	f.teacher.Call("PUT", peerURL, map[string]any{"criteria": cfg.Criteria, "combine": "percent", "release": "manual", "show_names": true, "per_criterion": false, "show_comments": false}, 200, nil)
	amaya.Call("GET", "/api/my/presentation-tasks/"+task.ID+"/peer-review", nil, 200, &mine)
	if len(mine.Mine[0].Reviews) != 0 || mine.Mine[0].Mark != 0 {
		t.Fatalf("before release: %+v", mine.Mine[0])
	}
	f.teacher.Call("PUT", peerURL, map[string]any{"criteria": cfg.Criteria, "combine": "percent", "release": "manual", "released_at": "2026-12-10T10:00:00Z", "show_names": true}, 200, nil)
	mine = grading.MyPeer{}
	amaya.Call("GET", "/api/my/presentation-tasks/"+task.ID+"/peer-review", nil, 200, &mine)
	if r := mine.Mine[0]; r.Mark != 60 || r.OutOf != 100 || r.Reviews[0].Reviewer == "" || r.Reviews[0].Scores != nil || r.Reviews[0].Comment != "" {
		t.Fatalf("released: %+v", r)
	}

	// In the class report, 60% for each Lion.
	var rep grading.ClassReport
	f.teacher.Call("GET", "/api/teacher/classrooms/"+f.class.ID+"/class-report", nil, 200, &rep)
	for _, s := range rep.Students {
		m, ok := s.Marks["peer:"+task.ID]
		switch s.UserID {
		case amaya.User.ID, ben.User.ID:
			if !ok || m.Pct != 60 {
				t.Fatalf("%s: %+v", s.Name, m)
			}
		case chen.User.ID:
			if ok {
				t.Fatalf("Chen has %+v", m)
			}
		}
	}
}
