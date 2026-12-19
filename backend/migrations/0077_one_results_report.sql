-- Results and the class report become one report (D-184), with one set of
-- weights: the report's. The Results tab's percentages are copied where the
-- report had none of its own for an item, or counted nothing at all.
UPDATE grading.report_items r
SET weight = least(1, w.weight / 100)
FROM grading.weights w
WHERE w.classroom_id = r.classroom_id AND w.kind = r.kind AND w.item_id = r.item_id AND r.weight = 0
	AND NOT EXISTS (SELECT 1 FROM grading.report_items x WHERE x.classroom_id = r.classroom_id AND x.weight > 0);

INSERT INTO grading.report_items (classroom_id, kind, item_id, included, weight, pick, updated_by)
SELECT w.classroom_id, w.kind, w.item_id, true, least(1, w.weight / 100), 'high', w.updated_by
FROM grading.weights w
ON CONFLICT DO NOTHING;

DROP TABLE grading.weights;

ALTER TABLE grading.report_options ADD COLUMN show_averages boolean NOT NULL DEFAULT false;
