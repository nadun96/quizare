-- Contribution (D-209): group members rate each other's part. Blended, a
-- member's share of the group mark is scaled by their rating over their
-- group's, held between factor_min and factor_max. Self-rating is optional.
ALTER TABLE grading.peer_rounds
    ADD COLUMN self_rating boolean NOT NULL DEFAULT false,
    ADD COLUMN factor_min numeric(3, 2) NOT NULL DEFAULT 0.5 CHECK (factor_min BETWEEN 0 AND 1),
    ADD COLUMN factor_max numeric(3, 2) NOT NULL DEFAULT 1.5 CHECK (factor_max BETWEEN 1 AND 5);
