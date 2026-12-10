-- Poll sessions (D-173): each time a poll is opened is a run, and when it
-- closes, who took part and every answer are kept with the run, so a poll
-- can be run again with a fresh start and each run still has its report.
CREATE TABLE poll.runs (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    poll_id      uuid NOT NULL REFERENCES poll.polls (id) ON DELETE CASCADE,
    n            int  NOT NULL,                 -- 1, 2, ... in the poll
    started_at   timestamptz NOT NULL DEFAULT now(),
    ended_at     timestamptz,
    participants int  NOT NULL DEFAULT 0,
    answers      int  NOT NULL DEFAULT 0,
    snapshot     jsonb,                         -- questions, and each participant's answers and score
    UNIQUE (poll_id, n)
);
CREATE UNIQUE INDEX runs_open_key ON poll.runs (poll_id) WHERE ended_at IS NULL;

-- Polls opened before: one run each, without a snapshot of their answers
-- (they are still in the poll until it is reset).
INSERT INTO poll.runs (poll_id, n, started_at, ended_at, participants, answers)
SELECT p.id, 1, p.opened_at, CASE WHEN p.status = 'open' THEN NULL ELSE coalesce(p.closed_at, p.opened_at) END,
    (SELECT count(*) FROM poll.participants x WHERE x.poll_id = p.id),
    (SELECT count(*) FROM poll.responses r WHERE r.poll_id = p.id)
FROM poll.polls p WHERE p.opened_at IS NOT NULL;
