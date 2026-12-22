-- Which try counts (D-204): the Results report can also average a student's
-- tries or take the latest, beside the highest and lowest.
ALTER TABLE grading.report_items DROP CONSTRAINT report_items_pick_check;
ALTER TABLE grading.report_items ADD CONSTRAINT report_items_pick_check CHECK (pick IN ('high', 'low', 'average', 'latest'));
