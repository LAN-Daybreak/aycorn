-- +goose Up

-- No porter stemmer: Porter-1 stems "deploy" to "deploi" but "deployment" to
-- "deploy", so stemmed prefix queries miss obvious matches. Plain unicode61
-- with diacritic folding plus the "term"* prefix queries built by
-- DocumentRepo.Search match deploy -> deployment and cafe -> café instead.

-- +goose StatementBegin
CREATE VIRTUAL TABLE document_fts USING fts5(
    title,
    fileName,
    markdown,
    content='document',
    content_rowid='id',
    tokenize='unicode61 remove_diacritics 2'
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER document_fts_ai AFTER INSERT ON document BEGIN
    INSERT INTO document_fts(rowid, title, fileName, markdown)
    VALUES (new.id, new.title, new.fileName, new.markdown);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER document_fts_ad AFTER DELETE ON document BEGIN
    INSERT INTO document_fts(document_fts, rowid, title, fileName, markdown)
    VALUES ('delete', old.id, old.title, old.fileName, old.markdown);
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER document_fts_au AFTER UPDATE OF title, fileName, markdown ON document BEGIN
    INSERT INTO document_fts(document_fts, rowid, title, fileName, markdown)
    VALUES ('delete', old.id, old.title, old.fileName, old.markdown);
    INSERT INTO document_fts(rowid, title, fileName, markdown)
    VALUES (new.id, new.title, new.fileName, new.markdown);
END;
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO document_fts(document_fts) VALUES('rebuild');
-- +goose StatementEnd

-- +goose Down

DROP TRIGGER IF EXISTS document_fts_au;
DROP TRIGGER IF EXISTS document_fts_ad;
DROP TRIGGER IF EXISTS document_fts_ai;
DROP TABLE IF EXISTS document_fts;
