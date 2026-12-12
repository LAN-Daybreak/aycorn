package repos

import (
	"database/sql"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

type AuthRepo struct {
	DB *sql.DB
}

func scanUser(s rowScanner, u *models.User) error {
	return s.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Theme, &u.CreatedAt)
}

func (r *AuthRepo) CreateUser(email, name, passwordHash string) (*models.User, error) {
	var id int
	if err := r.DB.QueryRow(
		"INSERT INTO user (email, name, password_hash) VALUES (?, ?, ?) RETURNING id;",
		email, name, passwordHash,
	).Scan(&id); err != nil {
		return nil, err
	}
	return r.FindUserByID(id)
}

func (r *AuthRepo) FindUserByEmail(email string) (*models.User, error) {
	return queryOne(r.DB, scanUser, "SELECT id, email, name, password_hash, COALESCE(theme, 'default'), created_at FROM user WHERE email = ? COLLATE NOCASE LIMIT 1;", email)
}

func (r *AuthRepo) FindUserByID(id int) (*models.User, error) {
	return queryOne(r.DB, scanUser, "SELECT id, email, name, password_hash, COALESCE(theme, 'default'), created_at FROM user WHERE id = ?;", id)
}

func (r *AuthRepo) UpdateUserTheme(id int, theme string) (*models.User, error) {
	n, err := execAffected(r.DB, "UPDATE user SET theme = ? WHERE id = ?;", theme, id)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, sql.ErrNoRows
	}
	return r.FindUserByID(id)
}

func (r *AuthRepo) CountUsers() (int, error) {
	var count int
	err := r.DB.QueryRow("SELECT COUNT(*) FROM user;").Scan(&count)
	return count, err
}

func (r *AuthRepo) ListUserNames() ([]string, error) {
	return queryScalars[string](r.DB, "SELECT COALESCE(name, '') FROM user ORDER BY id;")
}

func (r *AuthRepo) ListUsers() ([]models.User, error) {
	return queryRows(r.DB, func(s rowScanner, u *models.User) error {
		return s.Scan(&u.ID, &u.Email, &u.Name, &u.Theme, &u.CreatedAt)
	}, "SELECT id, email, name, COALESCE(theme, 'default'), created_at FROM user ORDER BY id;")
}

// CreateSessionIfPasswordHashMatches inserts a session only if the user's
// password_hash still matches expectedPasswordHash, preventing a concurrent
// password change from being raced by an in-flight login.
func (r *AuthRepo) CreateSessionIfPasswordHashMatches(s models.Session, expectedPasswordHash string) (bool, error) {
	n, err := execAffected(r.DB, `
		INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at)
		SELECT ?, id, ?, ?, ? FROM user WHERE id = ? AND password_hash = ?;`,
		s.TokenHash, s.CreatedAt, s.LastSeenAt, s.ExpiresAt, s.UserID, expectedPasswordHash,
	)
	return n == 1, err
}

func (r *AuthRepo) FindSessionByHash(tokenHash string, nowMs int64) (*models.Session, error) {
	return queryOne(r.DB, func(sc rowScanner, s *models.Session) error {
		return sc.Scan(&s.TokenHash, &s.UserID, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt)
	}, "SELECT token_hash, user_id, created_at, last_seen_at, expires_at FROM session WHERE token_hash = ? AND expires_at > ?;", tokenHash, nowMs)
}

func (r *AuthRepo) TouchSession(tokenHash string, lastSeenAt, expiresAt int64) error {
	_, err := r.DB.Exec("UPDATE session SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?;", lastSeenAt, expiresAt, tokenHash)
	return err
}

func (r *AuthRepo) DeleteSession(tokenHash string) error {
	_, err := r.DB.Exec("DELETE FROM session WHERE token_hash = ?;", tokenHash)
	return err
}

func (r *AuthRepo) DeleteExpiredSessions(nowMs int64) error {
	_, err := r.DB.Exec("DELETE FROM session WHERE expires_at <= ?;", nowMs)
	return err
}

// ChangePasswordAndRotateSession atomically verifies the current session is
// still live and the password hash hasn't raced with another change, updates
// the hash, revokes all prior sessions, API tokens, and OAuth tokens for the
// user, and inserts newSession.
func (r *AuthRepo) ChangePasswordAndRotateSession(
	userID int,
	expectedPasswordHash, newPasswordHash, currentSessionHash string,
	nowMs int64,
	newSession models.Session,
) (bool, error) {
	updated := false
	err := withTx(r.DB, func(tx *sql.Tx) error {
		var exists int
		err := tx.QueryRow(
			"SELECT 1 FROM session WHERE token_hash = ? AND user_id = ? AND expires_at > ?;",
			currentSessionHash, userID, nowMs,
		).Scan(&exists)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}

		n, err := execAffected(tx, "UPDATE user SET password_hash = ? WHERE id = ? AND password_hash = ?;", newPasswordHash, userID, expectedPasswordHash)
		if err != nil {
			return err
		}
		if n != 1 {
			return nil // stale hash: updated stays false
		}
		if _, err := tx.Exec("DELETE FROM session WHERE user_id = ?;", userID); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM api_token WHERE user_id = ?;", userID); err != nil {
			return err
		}
		if _, err := tx.Exec(
			"UPDATE oauth_token SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL;",
			nowMs, userID,
		); err != nil {
			return err
		}
		if _, err := tx.Exec(
			"INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?);",
			newSession.TokenHash, newSession.UserID, newSession.CreatedAt, newSession.LastSeenAt, newSession.ExpiresAt,
		); err != nil {
			return err
		}
		updated = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return updated, nil
}

func (r *AuthRepo) InsertLoginAttempt(a models.LoginAttempt) error {
	successInt := 0
	if a.Success {
		successInt = 1
	}
	_, err := r.DB.Exec(
		"INSERT INTO login_attempt (at, ip, account, user_id, success, reason) VALUES (?, ?, ?, ?, ?, ?);",
		a.At, a.IP, a.Account, a.UserID, successInt, a.Reason,
	)
	return err
}

func (r *AuthRepo) RecentIPFailures(ip string, sinceMs int64) ([]int64, error) {
	return queryScalars[int64](r.DB, "SELECT at FROM login_attempt WHERE ip = ? AND reason = 'bad_credentials' AND at > ? ORDER BY at DESC;", ip, sinceMs)
}

func (r *AuthRepo) RecentAccountFailuresSinceSuccess(account string, sinceMs int64) ([]int64, error) {
	return queryScalars[int64](r.DB, `
		SELECT at FROM login_attempt
		WHERE account = ?
		  AND reason = 'bad_credentials'
		  AND at > ?
		  AND id > COALESCE((SELECT MAX(id) FROM login_attempt WHERE account = ? AND success = 1), 0)
		ORDER BY at DESC;`,
		account, sinceMs, account,
	)
}

func (r *AuthRepo) PruneOldLoginAttempts(olderThanMs int64) error {
	_, err := r.DB.Exec("DELETE FROM login_attempt WHERE at < ?;", olderThanMs)
	return err
}
