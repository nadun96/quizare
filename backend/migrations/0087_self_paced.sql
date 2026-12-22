-- Self-paced questionnaires (D-205): a quiz session open between two dates.
-- Students start on their own; the session ends at closes_at.
ALTER TABLE live.sessions ADD COLUMN opens_at timestamptz, ADD COLUMN closes_at timestamptz;
CREATE INDEX sessions_closes_idx ON live.sessions (closes_at) WHERE closes_at IS NOT NULL AND status <> 'ended';
