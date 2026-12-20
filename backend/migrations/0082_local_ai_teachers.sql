-- The school's AI server for chosen teachers only (D-194).
ALTER TABLE llm.local ADD COLUMN selected_only boolean NOT NULL DEFAULT false; -- false: every teacher
CREATE TABLE llm.local_teachers (
    teacher_id uuid PRIMARY KEY REFERENCES auth.users (id) ON DELETE CASCADE,
    added_at   timestamptz NOT NULL DEFAULT now()
);
