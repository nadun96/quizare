-- Presenter notes (D-200): what the teacher wants to say on each slide, for
-- the presentation's teachers only. Kept by slide number, apart from the
-- slides, so a new file doesn't delete them.
CREATE TABLE presentation.notes (
    presentation_id uuid NOT NULL REFERENCES presentation.presentations(id) ON DELETE CASCADE,
    n               integer NOT NULL CHECK (n BETWEEN 1 AND 300),
    text            text NOT NULL CHECK (length(text) BETWEEN 1 AND 5000),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (presentation_id, n)
);
