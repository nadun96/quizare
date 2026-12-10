-- The Results tab shows every marked kind (D-177): polls, presentations and
-- peer reviews can be weighted there too.
ALTER TABLE grading.weights DROP CONSTRAINT weights_kind_check;
ALTER TABLE grading.weights ADD CONSTRAINT weights_kind_check CHECK (kind IN ('quiz', 'tutorial', 'offline', 'presentation', 'peer', 'poll'));
