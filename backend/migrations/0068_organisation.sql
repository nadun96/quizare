-- The institution (D-171): universities have faculties, faculties have
-- departments, departments have batches. People belong to a department, and
-- a student to one batch. A batch takes many courses (classrooms): linking a
-- batch to a course enrols its students, and later members follow; join
-- codes still work for anyone else. Admins keep all of it.
CREATE SCHEMA org;

CREATE TABLE org.universities (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    short_name text NOT NULL DEFAULT '' CHECK (length(short_name) <= 40),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX universities_name_key ON org.universities (lower(name));

CREATE TABLE org.faculties (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    university_id uuid NOT NULL REFERENCES org.universities (id) ON DELETE CASCADE,
    name          text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX faculties_name_key ON org.faculties (university_id, lower(name));

CREATE TABLE org.departments (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    faculty_id uuid NOT NULL REFERENCES org.faculties (id) ON DELETE CASCADE,
    name       text NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX departments_name_key ON org.departments (faculty_id, lower(name));

CREATE TABLE org.batches (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    department_id uuid NOT NULL REFERENCES org.departments (id) ON DELETE CASCADE,
    name          text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    intake_year   int CHECK (intake_year IS NULL OR intake_year BETWEEN 1990 AND 2100),
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX batches_name_key ON org.batches (department_id, lower(name));

ALTER TABLE auth.users
    ADD COLUMN department_id uuid REFERENCES org.departments (id) ON DELETE SET NULL,
    ADD COLUMN batch_id      uuid REFERENCES org.batches (id) ON DELETE SET NULL;
CREATE INDEX users_department_idx ON auth.users (department_id);
CREATE INDEX users_batch_idx ON auth.users (batch_id);

-- The batches a course (classroom) is taught to.
CREATE TABLE org.course_batches (
    classroom_id uuid NOT NULL REFERENCES content.classrooms (id) ON DELETE CASCADE,
    batch_id     uuid NOT NULL REFERENCES org.batches (id) ON DELETE CASCADE,
    linked_by    uuid REFERENCES auth.users (id) ON DELETE SET NULL,
    linked_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (classroom_id, batch_id)
);
CREATE INDEX course_batches_batch_idx ON org.course_batches (batch_id);
CREATE INDEX course_batches_linked_by_idx ON org.course_batches (linked_by);

-- Which batch brought a student into a course, if one did.
ALTER TABLE content.enrolments ADD COLUMN via_batch uuid REFERENCES org.batches (id) ON DELETE SET NULL;
CREATE INDEX enrolments_via_batch_idx ON content.enrolments (via_batch);
