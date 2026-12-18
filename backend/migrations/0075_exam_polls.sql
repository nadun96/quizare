-- Polls as exams (D-181): quizzes take all 20 question types of polls, and a
-- quiz can be made from a poll.
ALTER TABLE quiz.questions DROP CONSTRAINT questions_type_check;
ALTER TABLE quiz.questions ADD CONSTRAINT questions_type_check CHECK (type IN ('SINGLE', 'MULTI', 'MATCH', 'BLANK_OPT', 'BLANK_TEXT', 'DRAG', 'ESSAY',
    'SHORT_TEXT', 'CODE', 'NUMBER', 'SLIDER', 'DATE', 'TIME', 'RATING', 'LIKERT', 'MATRIX', 'WORD_CLOUD', 'FILE', 'AUDIO', 'VIDEO'));
ALTER TABLE quiz.quizzes ADD COLUMN source_poll_id uuid;
CREATE INDEX quizzes_source_poll_idx ON quiz.quizzes (source_poll_id) WHERE source_poll_id IS NOT NULL;

-- Files students upload or record as answers in a quiz session.
CREATE TABLE live.answer_files (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id   uuid NOT NULL REFERENCES live.sessions (id) ON DELETE CASCADE,
    attempt_id   uuid NOT NULL REFERENCES live.attempts (id) ON DELETE CASCADE,
    question_id  uuid NOT NULL,
    name         text NOT NULL,
    content_type text NOT NULL,
    size         integer NOT NULL,
    data         bytea NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (attempt_id, question_id)
);
CREATE INDEX answer_files_session_idx ON live.answer_files (session_id);
