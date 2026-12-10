-- Marks for taking part (D-175): a share of an assessment's mark that every
-- student who took part gets, whatever they scored; the rest follows their
-- score. None unless the teacher sets it.
ALTER TABLE grading.report_items ADD COLUMN participation numeric(5, 2) NOT NULL DEFAULT 0 CHECK (participation >= 0 AND participation <= 100);
