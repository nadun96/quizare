package tutorial_test

import (
	"reflect"
	"testing"

	"github.com/nadun96/quizplatform/internal/quiz"
	"github.com/nadun96/quizplatform/internal/tutorial"
)

// D-178: in a tutorial, an ordering question never comes already solved, and
// the items keep their order when the page is opened again.
func TestOrderingIsMixed(t *testing.T) {
	f := setup(t)
	var tu tutorial.Tutorial
	f.teacher.Call("POST", "/api/teacher/topics/"+f.topic.ID+"/tutorials", map[string]any{"title": "Order"}, 201, &tu)
	var q quiz.Question
	f.teacher.Call("POST", "/api/teacher/quizzes/"+tu.QuizID+"/questions", map[string]any{"code": "O1", "type": "DRAG", "text": "Put in order", "marks": 2,
		"body": map[string]any{"options": []map[string]string{{"id": "o1", "text": "A"}, {"id": "o2", "text": "B"}}}, "key": map[string]any{"order": []string{"o1", "o2"}}}, 201, &q)
	f.teacher.Call("POST", "/api/teacher/tutorials/"+tu.ID+"/pages", map[string]any{"title": "P", "blocks": []any{}, "question_ids": []string{q.ID}, "checkpoint": "none", "leaving": "allowed"}, 201, nil)
	f.teacher.Call("POST", "/api/teacher/tutorials/"+tu.ID+"/status", map[string]any{"status": "published"}, 200, nil)
	for range 4 {
		s := f.student(t)
		var v, again tutorial.RunView
		s.Call("POST", "/api/tutorials/"+tu.ID+"/open", nil, 200, &v)
		s.Call("POST", "/api/tutorials/"+tu.ID+"/open", nil, 200, &again)
		got := v.Page.Questions[0].Body.Options
		if got[0].ID != "o2" || !reflect.DeepEqual(got, again.Page.Questions[0].Body.Options) {
			t.Fatalf("shown %+v, then %+v", got, again.Page.Questions[0].Body.Options)
		}
		s.Call("POST", "/api/tutorials/"+tu.ID+"/answers", map[string]any{"page": 0, "responses": map[string]any{q.ID: map[string]any{"order": []string{"o1", "o2"}}}}, 200, &v)
	}
}
