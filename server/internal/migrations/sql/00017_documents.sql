-- +goose Up

-- +goose StatementBegin
CREATE TABLE document (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    project      INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    title        TEXT    NOT NULL,
    kind         TEXT    NOT NULL DEFAULT 'markdown' CHECK (kind IN ('markdown', 'pdf')),
    body         TEXT    NOT NULL DEFAULT '[]',
    markdown     TEXT    NOT NULL DEFAULT '',
    fileName     TEXT    NOT NULL DEFAULT '',
    mime         TEXT    NOT NULL DEFAULT 'text/markdown',
    fileSize     INTEGER NOT NULL DEFAULT 0,
    fileData     BLOB,
    isOutdated   INTEGER NOT NULL DEFAULT 0 CHECK (isOutdated IN (0, 1)),
    timeCreated  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    timeModified TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_document_project ON document(project);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_document_project_outdated ON document(project, isOutdated);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER setDocumentTimeModified
AFTER UPDATE ON document
FOR EACH ROW
WHEN NEW.timeModified IS OLD.timeModified
BEGIN
    UPDATE document SET timeModified = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE id = NEW.id;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE document_tag (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    project INTEGER NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name    TEXT    NOT NULL,
    color   TEXT    NOT NULL DEFAULT 'gray',
    UNIQUE(project, name COLLATE NOCASE)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE document_tag_assignment (
    document INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    tag      INTEGER NOT NULL REFERENCES document_tag(id) ON DELETE CASCADE,
    PRIMARY KEY (document, tag)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_document_tag_assignment_tag ON document_tag_assignment(tag);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE document_attachment (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    document    INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    mime        TEXT    NOT NULL,
    size        INTEGER NOT NULL,
    data        BLOB    NOT NULL,
    timeCreated TEXT    NOT NULL
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_document_attachment_document ON document_attachment(document);
-- +goose StatementEnd

-- +goose Down

DROP TRIGGER IF EXISTS setDocumentTimeModified;
DROP TABLE IF EXISTS document_attachment;
DROP TABLE IF EXISTS document_tag_assignment;
DROP TABLE IF EXISTS document_tag;
DROP TABLE IF EXISTS document;
