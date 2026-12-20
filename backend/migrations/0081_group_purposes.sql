-- Groups under purposes (D-192). A group set is now a purpose: "Lab work",
-- "Field trip". Besides joining and chance, its groups can be filled by hand
-- (or copied from another purpose's), and it can be attached to topics, whose
-- activities are offered its groups first.
ALTER TABLE content.group_sets DROP CONSTRAINT group_sets_forming_check;
ALTER TABLE content.group_sets ADD CONSTRAINT group_sets_forming_check CHECK (forming IN ('join', 'random', 'manual'));

CREATE TABLE content.group_set_topics (
	set_id   uuid NOT NULL REFERENCES content.group_sets (id) ON DELETE CASCADE,
	topic_id uuid NOT NULL REFERENCES content.topics (id) ON DELETE CASCADE,
	PRIMARY KEY (set_id, topic_id)
);
CREATE INDEX group_set_topics_topic_idx ON content.group_set_topics (topic_id);

-- Names are unique within a purpose, not the whole course: each can have a "Group 1".
DROP INDEX content.categories_name_key;
DROP INDEX content.categories_public_name_key;
CREATE UNIQUE INDEX categories_name_key ON content.categories (classroom_id, coalesce(set_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(name));
CREATE UNIQUE INDEX categories_public_name_key ON content.categories (classroom_id, coalesce(set_id, '00000000-0000-0000-0000-000000000000'::uuid), lower(public_name)) WHERE public_name IS NOT NULL;
