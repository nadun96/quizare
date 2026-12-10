-- Peer-reviewed assessments (D-174): on a group presentation task (D-166)
-- the teacher sets criteria, each with its most marks; classmates outside a
-- group score its presentation on them, with a comment. The marks combine as
-- a total, an average or a percentage, and the teacher decides what students
-- see: reviewers' names, each criterion's score, the comments, and when.
CREATE TABLE grading.peer_configs (
    task_id       uuid PRIMARY KEY REFERENCES grading.pres_tasks (id) ON DELETE CASCADE,
    criteria      jsonb NOT NULL DEFAULT '[]', -- [{id, name, max}]
    combine       text NOT NULL DEFAULT 'average' CHECK (combine IN ('sum', 'average', 'percent')),
    show_names    boolean NOT NULL DEFAULT false,
    per_criterion boolean NOT NULL DEFAULT true,
    show_comments boolean NOT NULL DEFAULT true,
    release       text NOT NULL DEFAULT 'presented' CHECK (release IN ('immediate', 'presented', 'manual')),
    released_at   timestamptz,
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE grading.peer_scores (
    submission_id uuid NOT NULL REFERENCES grading.pres_submissions (id) ON DELETE CASCADE,
    reviewer_id   uuid NOT NULL REFERENCES auth.users (id) ON DELETE CASCADE,
    scores        jsonb NOT NULL DEFAULT '{}', -- criterion id: marks
    total         numeric(9, 2) NOT NULL DEFAULT 0,
    comment       text NOT NULL DEFAULT '' CHECK (length(comment) <= 1000),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (submission_id, reviewer_id)
);
CREATE INDEX peer_scores_reviewer_idx ON grading.peer_scores (reviewer_id);

-- Peer marks count in the class report as their own item (kind peer, id the task).
ALTER TABLE grading.weights DROP CONSTRAINT weights_kind_check;
ALTER TABLE grading.weights ADD CONSTRAINT weights_kind_check CHECK (kind IN ('quiz', 'tutorial', 'offline', 'presentation', 'peer'));
ALTER TABLE grading.report_items DROP CONSTRAINT report_items_kind_check;
ALTER TABLE grading.report_items ADD CONSTRAINT report_items_kind_check CHECK (kind IN ('quiz', 'tutorial', 'poll', 'offline', 'presentation', 'peer'));
ALTER TABLE grading.groups DROP CONSTRAINT groups_kind_check;
ALTER TABLE grading.groups ADD CONSTRAINT groups_kind_check CHECK (kind IN ('class', 'quiz', 'tutorial', 'poll', 'offline', 'presentation', 'peer'));
