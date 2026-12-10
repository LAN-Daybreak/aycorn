-- +goose Up

-- Stores per-project manual task ordering as a JSON object mapping task IDs to
-- non-negative integer ranks (0 = bottom of list, higher = higher on the list).
-- New tasks receive max(rank) + 1 so they appear at the top without renumbering.
--
-- setProjectTimeModified only fires on name/workflow changes, so updating
-- taskOrder does not bump project.timeModified.
ALTER TABLE project ADD COLUMN taskOrder TEXT NOT NULL DEFAULT '{}';

UPDATE project
SET taskOrder = COALESCE(
    (
        SELECT json_group_object(CAST(ranked.id AS TEXT), ranked.rank)
        FROM (
            SELECT
                t.id,
                ROW_NUMBER() OVER (
                    ORDER BY
                        CASE WHEN s.type = 'done' THEN 0 ELSE 1 END ASC,
                        t.timeCreated ASC,
                        t.id ASC
                ) - 1 AS rank
            FROM task t
            INNER JOIN checklist c ON c.id = t.checklist
            INNER JOIN stage s ON s.id = t.stage
            WHERE c.project = project.id
        ) ranked
    ),
    '{}'
)
WHERE EXISTS (
    SELECT 1
    FROM task t
    INNER JOIN checklist c ON c.id = t.checklist
    WHERE c.project = project.id
);


-- +goose Down

ALTER TABLE project DROP COLUMN taskOrder;
