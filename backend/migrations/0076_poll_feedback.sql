-- AI feedback on poll answers, as they come in (D-182).
ALTER TABLE poll.questions ADD COLUMN ai jsonb;
-- How often a participant's answers were sent to the AI: what one person can cost is limited.
ALTER TABLE poll.participants ADD COLUMN ai_calls integer NOT NULL DEFAULT 0;

-- One row per answer: clearing the answer takes its feedback with it.
CREATE TABLE poll.feedback (
    participant_id uuid NOT NULL,
    question_id    uuid NOT NULL,
    poll_id        uuid NOT NULL REFERENCES poll.polls (id) ON DELETE CASCADE,
    job            uuid NOT NULL DEFAULT gen_random_uuid(), -- changes with the answer, so feedback on an older one is dropped
    value          jsonb NOT NULL,                          -- the answer the feedback is about
    status         text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'done', 'failed')),
    text           text NOT NULL DEFAULT '',
    error          text NOT NULL DEFAULT '',
    queued_at      timestamptz NOT NULL DEFAULT clock_timestamp(),
    done_at        timestamptz,
    PRIMARY KEY (participant_id, question_id),
    FOREIGN KEY (participant_id, question_id) REFERENCES poll.responses (participant_id, question_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX feedback_job_idx ON poll.feedback (job);
CREATE INDEX feedback_poll_idx ON poll.feedback (poll_id, question_id);
CREATE INDEX feedback_waiting_idx ON poll.feedback (poll_id, queued_at) WHERE status = 'pending';
