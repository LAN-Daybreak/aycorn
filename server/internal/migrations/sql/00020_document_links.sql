-- +goose Up

-- +goose StatementBegin
CREATE TABLE document_link (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    fromDocument INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    toDocument   INTEGER NOT NULL REFERENCES document(id) ON DELETE CASCADE,
    linkType     TEXT    NOT NULL DEFAULT 'relates_to'
                 CHECK (linkType IN ('sequence', 'parent_child', 'references', 'relates_to')),
    label        TEXT    NOT NULL DEFAULT '',
    timeCreated  TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE(fromDocument, toDocument, linkType),
    CHECK(fromDocument <> toDocument)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_document_link_from ON document_link(fromDocument);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_document_link_to ON document_link(toDocument);
-- +goose StatementEnd

-- Sequences are strict doubly-linked chains: one next and one previous per document.
-- +goose StatementBegin
CREATE UNIQUE INDEX idx_document_link_sequence_from ON document_link(fromDocument) WHERE linkType = 'sequence';
-- +goose StatementEnd

-- +goose StatementBegin
CREATE UNIQUE INDEX idx_document_link_sequence_to ON document_link(toDocument) WHERE linkType = 'sequence';
-- +goose StatementEnd

-- +goose Down

DROP TABLE IF EXISTS document_link;
