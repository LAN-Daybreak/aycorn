-- +goose Up

-- +goose StatementBegin
CREATE TABLE attachment (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    task        INTEGER NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    mime        TEXT    NOT NULL,
    size        INTEGER NOT NULL,
    data        BLOB    NOT NULL,
    timeCreated TEXT    NOT NULL
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_attachment_task ON attachment(task);
-- +goose StatementEnd

-- +goose Down

DROP TABLE IF EXISTS attachment;
