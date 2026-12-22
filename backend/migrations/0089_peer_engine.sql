-- One peer-review engine for every activity (D-207). A round belongs to an
-- activity (kind, item_id) and a form: classmates mark a whole piece of work
-- ('work'), or, later, single answers ('answers') or each other's part in a
-- group ('contribution'). Allocations say who reviews what; marks hold each
-- review. D-174's presentation peer review moves in as a work round whose id
-- is the task's, so report items and weights keep matching.
CREATE TABLE grading.peer_rounds (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    classroom_id  uuid NOT NULL REFERENCES content.classrooms (id) ON DELETE CASCADE,
    kind          text NOT NULL CHECK (kind IN ('session', 'tutorial', 'offline', 'presentation')),
    item_id       uuid NOT NULL,
    form          text NOT NULL DEFAULT 'work' CHECK (form IN ('work', 'answers', 'contribution')),
    criteria      jsonb NOT NULL DEFAULT '[]', -- [{id, name, max}]
    reviews_each  int NOT NULL DEFAULT 3 CHECK (reviews_each BETWEEN 0 AND 20), -- 0: every classmate's
    reviewers     text NOT NULL DEFAULT 'takers' CHECK (reviewers IN ('takers', 'course')),
    opens_at      timestamptz,
    closes_at     timestamptz CHECK (closes_at IS NULL OR opens_at IS NULL OR closes_at > opens_at),
    combine       text NOT NULL DEFAULT 'average' CHECK (combine IN ('sum', 'average', 'percent')),
    show_names    boolean NOT NULL DEFAULT false,
    per_criterion boolean NOT NULL DEFAULT true,
    show_comments boolean NOT NULL DEFAULT true,
    release       text NOT NULL DEFAULT 'closed' CHECK (release IN ('immediate', 'presented', 'closed', 'manual')),
    released_at   timestamptz,
    counts        text NOT NULL DEFAULT 'feedback' CHECK (counts IN ('feedback', 'separate', 'blend')),
    blend_weight  numeric(3, 2) NOT NULL DEFAULT 0 CHECK (blend_weight BETWEEN 0 AND 1),
    allocated_at  timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (kind, item_id, form)
);
CREATE INDEX peer_rounds_classroom_idx ON grading.peer_rounds (classroom_id);

-- Who reviews what. A target is a quiz attempt, a tutorial run, a student,
-- a group, or a group's presentation submission.
CREATE TABLE grading.peer_allocations (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    round_id    uuid NOT NULL REFERENCES grading.peer_rounds (id) ON DELETE CASCADE,
    reviewer_id uuid NOT NULL REFERENCES auth.users (id) ON DELETE CASCADE,
    target_kind text NOT NULL CHECK (target_kind IN ('attempt', 'run', 'user', 'group', 'submission')),
    target_id   uuid NOT NULL,
    position    int NOT NULL DEFAULT 0, -- the reviewer's own (shuffled) order
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (round_id, reviewer_id, target_id)
);
CREATE INDEX peer_allocations_reviewer_idx ON grading.peer_allocations (reviewer_id);
CREATE INDEX peer_allocations_target_idx ON grading.peer_allocations (round_id, target_id);

-- A review's marks. The teacher can leave out one they find unfair.
CREATE TABLE grading.peer_marks (
    allocation_id uuid PRIMARY KEY REFERENCES grading.peer_allocations (id) ON DELETE CASCADE,
    scores        jsonb NOT NULL DEFAULT '{}', -- criterion id: marks
    total         numeric(9, 2) NOT NULL DEFAULT 0,
    comment       text NOT NULL DEFAULT '' CHECK (length(comment) <= 1000),
    excluded      boolean NOT NULL DEFAULT false,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

-- Whose work a target is: the people it counts for, and who may not review it.
CREATE FUNCTION grading.peer_owners(target_kind text, target_id uuid) RETURNS SETOF uuid
LANGUAGE sql STABLE AS $$
    SELECT a.user_id FROM live.attempts a WHERE target_kind = 'attempt' AND a.id = target_id
    UNION SELECT r.user_id FROM tutorial.runs r WHERE target_kind = 'run' AND r.id = target_id
    UNION SELECT target_id WHERE target_kind = 'user'
    UNION SELECT e.user_id FROM content.enrolment_categories ec JOIN content.enrolments e ON e.id = ec.enrolment_id
        WHERE target_kind = 'group' AND ec.category_id = target_id
    UNION SELECT e.user_id FROM grading.pres_submissions x JOIN content.enrolment_categories ec ON ec.category_id = x.category_id
        JOIN content.enrolments e ON e.id = ec.enrolment_id WHERE target_kind = 'submission' AND x.id = target_id
$$;

-- Rounds and reviews go with what they are about (no foreign key can point
-- at several tables).
CREATE INDEX peer_rounds_item_idx ON grading.peer_rounds (item_id);
CREATE INDEX peer_allocations_target_only_idx ON grading.peer_allocations (target_id);
CREATE FUNCTION grading.peer_forget_item() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM grading.peer_rounds WHERE item_id = OLD.id;
    RETURN OLD;
END $$;
CREATE FUNCTION grading.peer_forget_target() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM grading.peer_allocations WHERE target_id = OLD.id;
    RETURN OLD;
END $$;
CREATE TRIGGER peer_forget AFTER DELETE ON live.sessions FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_item();
CREATE TRIGGER peer_forget AFTER DELETE ON tutorial.tutorials FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_item();
CREATE TRIGGER peer_forget AFTER DELETE ON grading.offline_assignments FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_item();
CREATE TRIGGER peer_forget AFTER DELETE ON grading.pres_tasks FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_item();
CREATE TRIGGER peer_forget AFTER DELETE ON live.attempts FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_target();
CREATE TRIGGER peer_forget AFTER DELETE ON tutorial.runs FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_target();
CREATE TRIGGER peer_forget AFTER DELETE ON grading.pres_submissions FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_target();
CREATE TRIGGER peer_forget AFTER DELETE ON content.categories FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_target();
CREATE TRIGGER peer_forget AFTER DELETE ON auth.users FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_target();

-- D-174's reviews move in.
INSERT INTO grading.peer_rounds (id, classroom_id, kind, item_id, form, criteria, reviews_each, reviewers, combine,
        show_names, per_criterion, show_comments, release, released_at, counts, updated_at)
    SELECT c.task_id, t.classroom_id, 'presentation', c.task_id, 'work', c.criteria, 0, 'course', c.combine,
        c.show_names, c.per_criterion, c.show_comments, c.release, c.released_at, 'separate', c.updated_at
    FROM grading.peer_configs c JOIN grading.pres_tasks t ON t.id = c.task_id;
INSERT INTO grading.peer_allocations (round_id, reviewer_id, target_kind, target_id, created_at)
    SELECT x.task_id, s.reviewer_id, 'submission', s.submission_id, s.updated_at
    FROM grading.peer_scores s JOIN grading.pres_submissions x ON x.id = s.submission_id
    JOIN grading.peer_rounds r ON r.id = x.task_id;
INSERT INTO grading.peer_marks (allocation_id, scores, total, comment, created_at, updated_at)
    SELECT a.id, s.scores, s.total, s.comment, s.updated_at, s.updated_at
    FROM grading.peer_scores s JOIN grading.peer_allocations a ON a.target_id = s.submission_id AND a.reviewer_id = s.reviewer_id;
DROP TABLE grading.peer_scores;
DROP TABLE grading.peer_configs;
