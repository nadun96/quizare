-- A lecture presentation's polls and whiteboards (D-176): a poll can belong
-- to one of the course's presentations, run with the whole class, each
-- student on their own, or in the course's groups, with or without its
-- whiteboard (D-47); students following the presentation are shown it.
ALTER TABLE poll.polls ADD COLUMN presentation_id uuid REFERENCES presentation.presentations (id) ON DELETE SET NULL;
CREATE INDEX polls_presentation_idx ON poll.polls (presentation_id) WHERE presentation_id IS NOT NULL;
