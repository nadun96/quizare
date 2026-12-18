package llm

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/nadun96/quizplatform/internal/platform/httpx"
	"github.com/nadun96/quizplatform/internal/platform/jobs"
	"github.com/nadun96/quizplatform/internal/poll"
	"github.com/nadun96/quizplatform/internal/quiz"
)

// Feedback on poll answers as they come in (D-182), with the same keys,
// limits and pseudonyms as marking. It has its own queue, so a class's
// essays being marked don't keep a live poll waiting.

// Polls is the slice of the poll module the gateway writes feedback for.
type Polls interface {
	FeedbackItem(ctx context.Context, job string) (poll.FeedbackItem, error)
	ApplyFeedback(ctx context.Context, job, text string) error
	FeedbackFailed(ctx context.Context, job, reason string) error
}

func (s *Service) SetPolls(p Polls) { s.polls = p }

type PollArgs struct {
	poll.FeedbackJob
}

func (PollArgs) Kind() string { return "llm_poll_feedback" }

// InsertOpts: an answer has one job; changing it makes a new one, and the old
// one then finds nothing to do.
func (PollArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueuePolls, MaxAttempts: 4}
}

// HasKey reports whether the teacher's AI can be used: their own key or the school's.
func (s *Service) HasKey(ctx context.Context, teacherID string) (bool, error) {
	k, err := s.resolveKey(ctx, s.pool, teacherID, "")
	return k != nil, err
}

// EnqueuePollTx implements poll.FeedbackQueue.
func (s *Service) EnqueuePollTx(ctx context.Context, tx pgx.Tx, job poll.FeedbackJob, delay time.Duration) (bool, error) {
	k, err := s.resolveKey(ctx, tx, job.TeacherID, "")
	if err != nil || k == nil {
		return false, err
	}
	_, err = s.jobs.InsertTx(ctx, tx, PollArgs{job}, &river.InsertOpts{ScheduledAt: time.Now().Add(delay)})
	return err == nil, err
}

type PollWorker struct {
	river.WorkerDefaults[PollArgs]
	Service *Service
}

func (w *PollWorker) Timeout(*river.Job[PollArgs]) time.Duration { return 120 * time.Second }

func (w *PollWorker) Work(ctx context.Context, job *river.Job[PollArgs]) error {
	return settle(w.Service.ProcessPoll(ctx, job.Args.Job), job.Attempt >= job.MaxAttempts, func(reason string) error {
		return w.Service.polls.FeedbackFailed(ctx, job.Args.Job, reason)
	})
}

// ProcessPoll writes the feedback for one poll answer.
func (s *Service) ProcessPoll(ctx context.Context, job string) error {
	it, err := s.polls.FeedbackItem(ctx, job)
	if errors.Is(err, httpx.ErrNotFound) {
		return nil // changed, cleared, or turned off since
	}
	if err != nil {
		return err
	}
	k, err := s.resolveKey(ctx, s.pool, it.TeacherID, "")
	if err != nil {
		return err
	}
	if k == nil {
		return &PermanentError{"the teacher's API key was removed"}
	}
	if !s.limiter.Allow(it.TeacherID) {
		return errRateLimited
	}
	r := GradeRequest{Pseudonym: pseudonym("poll:" + it.Who), QuestionType: quiz.Type(it.Question.Type), Question: it.Question.Text, ModelAnswer: it.Right,
		Rubric: it.Question.AI.Rubric, Guidance: it.Question.AI.Guidance, Answer: Scrub(it.Answer), FeedbackOnly: true, NoMark: true, WantsFeedback: true}
	res, err := s.call(ctx, k, "", r)
	if err != nil {
		return err
	}
	res, _, _ = Check(r, res)
	if strings.TrimSpace(res.Feedback) == "" {
		return errors.New("the AI gave no feedback")
	}
	return s.polls.ApplyFeedback(ctx, job, res.Feedback)
}
