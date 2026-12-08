-- A classroom's icon (D-167): a small square picture, re-encoded as a
-- 128×128 JPEG like profile pictures (D-49), so no metadata is kept.
CREATE TABLE content.classroom_icons (
    classroom_id uuid PRIMARY KEY REFERENCES content.classrooms (id) ON DELETE CASCADE,
    image        bytea       NOT NULL CHECK (octet_length(image) <= 262144),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
-- Changes whenever the icon does, so browsers can cache /api/classrooms/{id}/icon?v=….
ALTER TABLE content.classrooms ADD COLUMN icon_version text;
