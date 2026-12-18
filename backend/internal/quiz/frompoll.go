package quiz

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/nadun96/quizplatform/internal/platform/audit"
	"github.com/nadun96/quizplatform/internal/platform/httpx"
)

// CreateFromPoll makes a quiz, ready to start, of a poll's questions
// (D-181). Nothing is left behind when a question can't be used.
func (s *Service) CreateFromPoll(ctx context.Context, teacherID, topicID, pollID string, in QuizInput, qs []Question) (Quiz, error) {
	if err := in.validate(true); err != nil {
		return Quiz{}, err
	}
	tc, err := s.topics.TopicContext(ctx, teacherID, topicID)
	if err != nil {
		return Quiz{}, err
	}
	if tc.ClassroomArchived {
		return Quiz{}, httpx.Conflict("the classroom is archived")
	}
	f := map[string]string{}
	for i := range qs {
		qs[i].Normalise()
		errs := qs[i].Validate()
		keys := make([]string, 0, len(errs))
		for k := range errs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			f[fmt.Sprintf("questions.%d.%s", i, k)] = fmt.Sprintf("question %d: %s", i+1, errs[k])
		}
	}
	if len(f) > 0 {
		return Quiz{}, httpx.Invalid(f)
	}
	var id string
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		raw := []byte("{}")
		if in.Settings != nil {
			raw = in.Settings.JSON()
		}
		if err := tx.QueryRow(ctx, `INSERT INTO quiz.quizzes(topic_id, teacher_id, title, settings, status, source_poll_id) VALUES ($1,$2,$3,$4,'ready',$5) RETURNING id`,
			topicID, teacherID, strings.TrimSpace(*in.Title), raw, pollID).Scan(&id); err != nil {
			return err
		}
		for i := range qs {
			if err := insertQuestion(ctx, tx, id, &qs[i]); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, teacherID, "exam_from_poll", "quiz", id, map[string]any{"poll": pollID, "questions": len(qs)})
	})
	if err != nil {
		return Quiz{}, err
	}
	return s.GetQuiz(ctx, teacherID, id)
}

// FromPoll lists the exams made from a poll, newest first.
func (s *Service) FromPoll(ctx context.Context, teacherID, pollID string) ([]Quiz, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+quizCols+` FROM quiz.quizzes q WHERE q.source_poll_id=$1 AND `+mayTeach+` ORDER BY q.created_at DESC LIMIT 50`, pollID, teacherID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Quiz, error) { return scanQuiz(r) })
	if list == nil {
		list = []Quiz{}
	}
	return list, err
}
