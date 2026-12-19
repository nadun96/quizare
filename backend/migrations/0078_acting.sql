-- An admin opens the platform as a teacher (D-186): the admin's own session
-- carries whom it stands for and until when. Every other rule about the
-- session (idle time, expiry) stays the admin's.
ALTER TABLE auth.sessions
	ADD COLUMN acting_as uuid REFERENCES auth.users (id) ON DELETE SET NULL,
	ADD COLUMN acting_until timestamptz;
