-- +goose Up

-- +goose StatementBegin
CREATE TABLE task_document (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    task        INTEGER NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    document    INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    timeCreated TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(task, document)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_task_document_task ON task_document(task);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_task_document_document ON task_document(document);
-- +goose StatementEnd

-- +goose Down

DROP TABLE IF EXISTS task_document;
