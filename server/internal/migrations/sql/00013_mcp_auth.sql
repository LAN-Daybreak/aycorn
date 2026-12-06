-- +goose Up

-- +goose StatementBegin
CREATE TABLE api_token (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    name         TEXT    NOT NULL,
    token_prefix TEXT    NOT NULL,
    token_hash   TEXT    NOT NULL UNIQUE,
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER,
    expires_at   INTEGER
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_api_token_user_id ON api_token(user_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE oauth_client (
    client_id                  TEXT    PRIMARY KEY,
    client_name                TEXT    NOT NULL,
    redirect_uris              TEXT    NOT NULL,
    token_endpoint_auth_method TEXT    NOT NULL DEFAULT 'none',
    created_at                 INTEGER NOT NULL,
    last_used_at               INTEGER
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE oauth_auth_code (
    code_hash             TEXT    PRIMARY KEY,
    family_id             TEXT    NOT NULL DEFAULT '',
    client_id             TEXT    NOT NULL REFERENCES oauth_client(client_id) ON DELETE CASCADE,
    user_id               INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    redirect_uri          TEXT    NOT NULL,
    code_challenge        TEXT    NOT NULL,
    code_challenge_method TEXT    NOT NULL DEFAULT 'S256',
    scope                 TEXT    NOT NULL DEFAULT '',
    resource              TEXT    NOT NULL DEFAULT '',
    created_at            INTEGER NOT NULL,
    expires_at            INTEGER NOT NULL,
    used_at               INTEGER
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_oauth_auth_code_expires_at ON oauth_auth_code(expires_at);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE oauth_token (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    family_id          TEXT    NOT NULL,
    client_id          TEXT    NOT NULL REFERENCES oauth_client(client_id) ON DELETE CASCADE,
    user_id            INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    access_token_hash  TEXT    NOT NULL UNIQUE,
    refresh_token_hash TEXT    NOT NULL UNIQUE,
    scope              TEXT    NOT NULL DEFAULT '',
    resource           TEXT    NOT NULL DEFAULT '',
    created_at         INTEGER NOT NULL,
    last_used_at       INTEGER,
    access_expires_at  INTEGER NOT NULL,
    refresh_expires_at INTEGER NOT NULL,
    rotated_at         INTEGER,
    revoked_at         INTEGER
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_oauth_token_user_id ON oauth_token(user_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_oauth_token_client_id ON oauth_token(client_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_oauth_token_family_id ON oauth_token(family_id);
-- +goose StatementEnd

-- +goose Down

DROP TABLE IF EXISTS oauth_token;
DROP TABLE IF EXISTS oauth_auth_code;
DROP TABLE IF EXISTS oauth_client;
DROP TABLE IF EXISTS api_token;
