-- Answer review (D-208): classmates review single answers to the questions
-- the teacher picks; polls in a course join the peer engine. An answer is a
-- target of its own: its id comes from the attempt, run or poll participant
-- (source_id) and the question (question_id).
ALTER TABLE grading.peer_rounds DROP CONSTRAINT peer_rounds_kind_check;
ALTER TABLE grading.peer_rounds ADD CONSTRAINT peer_rounds_kind_check CHECK (kind IN ('session', 'tutorial', 'offline', 'presentation', 'poll'));
ALTER TABLE grading.peer_rounds ADD COLUMN questions uuid[] NOT NULL DEFAULT '{}';

ALTER TABLE grading.peer_allocations DROP CONSTRAINT peer_allocations_target_kind_check;
ALTER TABLE grading.peer_allocations ADD CONSTRAINT peer_allocations_target_kind_check
    CHECK (target_kind IN ('attempt', 'run', 'user', 'group', 'submission', 'participant', 'answer'));
ALTER TABLE grading.peer_allocations ADD COLUMN source_id uuid, ADD COLUMN question_id uuid;
CREATE INDEX peer_allocations_source_idx ON grading.peer_allocations (source_id) WHERE source_id IS NOT NULL;

CREATE OR REPLACE FUNCTION grading.peer_owners(target_kind text, target_id uuid) RETURNS SETOF uuid
LANGUAGE sql STABLE AS $$
    SELECT a.user_id FROM live.attempts a WHERE target_kind = 'attempt' AND a.id = target_id
    UNION SELECT r.user_id FROM tutorial.runs r WHERE target_kind = 'run' AND r.id = target_id
    UNION SELECT target_id WHERE target_kind = 'user'
    UNION SELECT e.user_id FROM content.enrolment_categories ec JOIN content.enrolments e ON e.id = ec.enrolment_id
        WHERE target_kind = 'group' AND ec.category_id = target_id
    UNION SELECT e.user_id FROM grading.pres_submissions x JOIN content.enrolment_categories ec ON ec.category_id = x.category_id
        JOIN content.enrolments e ON e.id = ec.enrolment_id WHERE target_kind = 'submission' AND x.id = target_id
    UNION SELECT p.user_id FROM poll.participants p WHERE target_kind = 'participant' AND p.id = target_id AND p.user_id IS NOT NULL
    UNION SELECT coalesce(a.user_id, r.user_id, p.user_id) FROM (SELECT DISTINCT source_id FROM grading.peer_allocations
            WHERE target_kind = 'answer' AND peer_allocations.target_id = peer_owners.target_id) s
        LEFT JOIN live.attempts a ON a.id = s.source_id LEFT JOIN tutorial.runs r ON r.id = s.source_id LEFT JOIN poll.participants p ON p.id = s.source_id
        WHERE target_kind = 'answer' AND coalesce(a.user_id, r.user_id, p.user_id) IS NOT NULL
$$;

CREATE OR REPLACE FUNCTION grading.peer_forget_target() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM grading.peer_allocations WHERE target_id = OLD.id OR source_id = OLD.id;
    RETURN OLD;
END $$;
CREATE TRIGGER peer_forget AFTER DELETE ON poll.polls FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_item();
CREATE TRIGGER peer_forget AFTER DELETE ON poll.participants FOR EACH ROW EXECUTE FUNCTION grading.peer_forget_target();
