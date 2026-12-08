-- How a poll or meeting looks (D-169): the cartoon look of D-150, or the
-- classic one. Polls have looked like cartoons since D-150 and meetings never
-- did, so each keeps its look; new ones follow the teacher's activity_look
-- setting, and the teacher can change it afterwards.
ALTER TABLE poll.polls ADD COLUMN look text NOT NULL DEFAULT 'cartoon' CHECK (look IN ('cartoon', 'classic'));
ALTER TABLE meet.meetings ADD COLUMN look text NOT NULL DEFAULT 'classic' CHECK (look IN ('cartoon', 'classic'));
