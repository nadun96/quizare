-- Indexes for the foreign keys of 0078 and 0079 (D-119): deleting a user, a
-- student or a set of groups looks these up.
CREATE INDEX sessions_acting_idx ON auth.sessions (acting_as) WHERE acting_as IS NOT NULL;
CREATE INDEX group_sets_created_by_idx ON content.group_sets (created_by);
CREATE INDEX group_votes_voter_idx ON content.group_votes (voter_id);
CREATE INDEX group_votes_candidate_idx ON content.group_votes (candidate_id);
CREATE INDEX offline_assignments_group_set_idx ON grading.offline_assignments (group_set_id) WHERE group_set_id IS NOT NULL;
CREATE INDEX pres_tasks_group_set_idx ON grading.pres_tasks (group_set_id) WHERE group_set_id IS NOT NULL;
