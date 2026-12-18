-- When AI marks (D-179): answers can wait until the session ends, or until the
-- teacher starts the batch or its time comes.
ALTER TABLE eval.marks
    ADD COLUMN ai_wait text NOT NULL DEFAULT '' CHECK (ai_wait IN ('', 'mark', 'feedback')),
    ADD COLUMN ai_criteria jsonb; -- marks per rubric criterion (D-180)
CREATE INDEX marks_ai_wait_idx ON eval.marks (attempt_id) WHERE ai_wait <> '';

-- A session's scheduled or last AI batch.
CREATE TABLE eval.ai_batches (
    session_id   uuid        PRIMARY KEY REFERENCES live.sessions (id) ON DELETE CASCADE,
    run_at       timestamptz,          -- NULL: nothing scheduled
    requested_by uuid,
    ran_at       timestamptz,
    queued       int         NOT NULL DEFAULT 0 -- answers sent to the AI by the last batch
);
