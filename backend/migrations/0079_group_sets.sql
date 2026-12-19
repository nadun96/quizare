-- Groups made for an assessment (D-187): a set of them, students joining by
-- themselves for a time or spread at random, then each group's leader voted
-- by its members, chosen by the teacher or at random. Deadlines are settled
-- when someone looks and by a job every minute.
CREATE TABLE content.group_sets (
	id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
	classroom_id uuid NOT NULL REFERENCES content.classrooms (id) ON DELETE CASCADE,
	name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 50),
	forming      text NOT NULL CHECK (forming IN ('join', 'random')),
	max_size     int CHECK (max_size BETWEEN 1 AND 1000),
	balance      boolean NOT NULL DEFAULT true,          -- spread each gender evenly
	join_until   timestamptz,                            -- no time: until the teacher closes it
	placed_at    timestamptz,                            -- joining is over; everyone has a group
	leaders      text NOT NULL CHECK (leaders IN ('vote', 'teacher', 'random', 'none')),
	lead_minutes int CHECK (lead_minutes BETWEEN 1 AND 43200),
	lead_until   timestamptz,                            -- set when joining is over
	led_at       timestamptz,                            -- the leaders are settled
	created_by   uuid REFERENCES auth.users (id) ON DELETE SET NULL,
	created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX group_sets_classroom_idx ON content.group_sets (classroom_id);
CREATE INDEX group_sets_open_idx ON content.group_sets (id) WHERE led_at IS NULL;

-- A course's own groups have no set.
ALTER TABLE content.categories ADD COLUMN set_id uuid REFERENCES content.group_sets (id) ON DELETE CASCADE;
CREATE INDEX categories_set_idx ON content.categories (set_id) WHERE set_id IS NOT NULL;

-- One vote a member for their group's leader; they may change it until the time is up.
CREATE TABLE content.group_votes (
	category_id  uuid NOT NULL REFERENCES content.categories (id) ON DELETE CASCADE,
	voter_id     uuid NOT NULL REFERENCES content.enrolments (id) ON DELETE CASCADE,
	candidate_id uuid NOT NULL REFERENCES content.enrolments (id) ON DELETE CASCADE,
	voted_at     timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (category_id, voter_id)
);

-- The groups an assessment uses: a set, or the course's own. A set in use can't be deleted.
ALTER TABLE grading.offline_assignments ADD COLUMN group_set_id uuid REFERENCES content.group_sets (id);
ALTER TABLE grading.pres_tasks ADD COLUMN group_set_id uuid REFERENCES content.group_sets (id);
