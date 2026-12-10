-- +goose Up
-- Replace single free-text task.assignee column with a multi-assignee join table.
CREATE TABLE task_assignee (
    task     INTEGER NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    name     TEXT    NOT NULL COLLATE NOCASE,
    position INTEGER NOT NULL,
    PRIMARY KEY (task, name)
);

CREATE INDEX idx_task_assignee_name ON task_assignee(name);

INSERT OR IGNORE INTO task_assignee (task, name, position)
SELECT id, TRIM(assignee), 0
  FROM task
 WHERE TRIM(COALESCE(assignee, '')) <> '';

ALTER TABLE task DROP COLUMN assignee;

-- +goose StatementBegin
CREATE TRIGGER touchTaskOnAssigneeInsert
AFTER INSERT ON task_assignee
FOR EACH ROW
BEGIN
    UPDATE task SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
     WHERE id = NEW.task;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER touchTaskOnAssigneeDelete
AFTER DELETE ON task_assignee
FOR EACH ROW
BEGIN
    UPDATE task SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
     WHERE id = OLD.task;
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER IF EXISTS touchTaskOnAssigneeInsert;
DROP TRIGGER IF EXISTS touchTaskOnAssigneeDelete;

ALTER TABLE task ADD COLUMN assignee VARCHAR;

UPDATE task
   SET assignee = COALESCE(
         (SELECT name FROM task_assignee WHERE task = task.id ORDER BY position ASC LIMIT 1),
         ''
       );

DROP INDEX IF EXISTS idx_task_assignee_name;
DROP TABLE IF EXISTS task_assignee;
