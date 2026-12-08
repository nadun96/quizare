-- How a session looks (D-169): classic, as sessions always have, or the
-- cartoon look of polls (D-150). New sessions follow the teacher's setting.
ALTER TABLE tutoring.sessions ADD COLUMN look text NOT NULL DEFAULT 'classic' CHECK (look IN ('cartoon', 'classic'));
