-- +goose Up

-- Project totals and completed counts follow project -> checklist -> task.
CREATE INDEX idx_checklist_project ON checklist(project);
CREATE INDEX idx_task_checklist_stage ON task(checklist, stage);

-- Match the global task list order so a page does not require a full sort.
CREATE INDEX idx_task_planned_order ON task(timePlannedStart, timePlannedEnd, timeCreated DESC, id);

-- +goose Down

DROP INDEX idx_task_planned_order;
DROP INDEX idx_task_checklist_stage;
DROP INDEX idx_checklist_project;
