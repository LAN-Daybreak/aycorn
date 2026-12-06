-- +goose Up

-- +goose StatementBegin
CREATE TABLE user (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    email         TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    name          TEXT    NOT NULL,
    password_hash TEXT    NOT NULL,
    created_at    TEXT    NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE session (
    token_hash   TEXT    PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES user(id) ON DELETE CASCADE,
    created_at   INTEGER NOT NULL,
    last_seen_at INTEGER NOT NULL,
    expires_at   INTEGER NOT NULL
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_session_user_id ON session(user_id);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_session_expires_at ON session(expires_at);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE login_attempt (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    at      INTEGER NOT NULL,
    ip      TEXT    NOT NULL,
    account TEXT    NOT NULL,
    user_id INTEGER REFERENCES user(id) ON DELETE SET NULL,
    success INTEGER NOT NULL DEFAULT 0 CHECK(success IN (0, 1)),
    reason  TEXT    NOT NULL
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_login_attempt_ip_at ON login_attempt(ip, at);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_login_attempt_account_at ON login_attempt(account, at);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE INDEX idx_login_attempt_at ON login_attempt(at);
-- +goose StatementEnd

-- +goose Down

DROP TABLE IF EXISTS login_attempt;
DROP TABLE IF EXISTS session;
DROP TABLE IF EXISTS user;
