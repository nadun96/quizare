-- Tutorial tries (D-206): a student who finished may work through a tutorial
-- again while tries are left. Each try is its own run; the current one has no
-- superseded_at. The tutorial says how many tries and which one counts.
ALTER TABLE tutorial.tutorials
    ADD COLUMN tries int NOT NULL DEFAULT 1 CHECK (tries BETWEEN 0 AND 50),
    ADD COLUMN tries_count text NOT NULL DEFAULT 'highest' CHECK (tries_count IN ('highest', 'average', 'latest'));
ALTER TABLE tutorial.runs
    ADD COLUMN try int NOT NULL DEFAULT 1,
    ADD COLUMN superseded_at timestamptz;
ALTER TABLE tutorial.runs DROP CONSTRAINT runs_tutorial_id_user_id_key;
ALTER TABLE tutorial.runs ADD CONSTRAINT runs_tutorial_user_try_key UNIQUE (tutorial_id, user_id, try);
CREATE UNIQUE INDEX runs_current_idx ON tutorial.runs (tutorial_id, user_id) WHERE superseded_at IS NULL;
