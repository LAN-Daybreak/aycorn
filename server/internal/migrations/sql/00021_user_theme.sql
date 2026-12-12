-- +goose Up

-- +goose StatementBegin
ALTER TABLE user ADD COLUMN theme TEXT NOT NULL DEFAULT 'default';
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
ALTER TABLE user DROP COLUMN theme;
-- +goose StatementEnd
