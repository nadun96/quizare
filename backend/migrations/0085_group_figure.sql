-- Group avatars (D-203): an emoji shown on the group's colour wherever the
-- group is. Its teacher or its leader picks it from the same list as people's.
ALTER TABLE content.categories
    ADD COLUMN figure text CHECK (figure IS NULL OR length(figure) BETWEEN 1 AND 8);
