package repos

import (
	"database/sql"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

type AuthRepo struct {
	DB *sql.DB
}

func (r *AuthRepo) CreateUser(email, name, passwordHash string) (*models.User, error) {
	var id int
	err := r.DB.QueryRow(
		"INSERT INTO user (email, name, password_hash) VALUES (?, ?, ?) RETURNING id;",
		email, name, passwordHash,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.FindUserByID(id)
}

func (r *AuthRepo) FindUserByEmail(email string) (*models.User, error) {
	row := r.DB.QueryRow(
		"SELECT id, email, name, password_hash, created_at FROM user WHERE email = ? COLLATE NOCASE LIMIT 1;",
		email,
	)
	u := models.User{}
	if err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.CreatedAt); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *AuthRepo) FindUserByID(id int) (*models.User, error) {
	row := r.DB.QueryRow(
		"SELECT id, email, name, password_hash, created_at FROM user WHERE id = ?;",
		id,
	)
	u := models.User{}
	if err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.CreatedAt); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *AuthRepo) CountUsers() (int, error) {
	var count int
	err := r.DB.QueryRow("SELECT COUNT(*) FROM user;").Scan(&count)
	return count, err
}

func (r *AuthRepo) ListUserNames() ([]string, error) {
	rows, err := r.DB.Query("SELECT COALESCE(name, '') FROM user ORDER BY id;")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func (r *AuthRepo) ListUsers() ([]models.User, error) {
	rows, err := r.DB.Query("SELECT id, email, name, created_at FROM user ORDER BY id;")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []models.User{}
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// CreateSessionIfPasswordHashMatches inserts a session only if the user still
// exists with expectedPasswordHash, preventing a concurrent password change
// from leaving behind a session created from a stale password check.
func (r *AuthRepo) CreateSessionIfPasswordHashMatches(s models.Session, expectedPasswordHash string) (bool, error) {
	res, err := r.DB.Exec(`
		INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at)
		SELECT ?, id, ?, ?, ?
		FROM user
		WHERE id = ? AND password_hash = ?;`,
		s.TokenHash, s.CreatedAt, s.LastSeenAt, s.ExpiresAt,
		s.UserID, expectedPasswordHash,
	)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

func (r *AuthRepo) FindSessionByHash(tokenHash string, nowMs int64) (*models.Session, error) {
	row := r.DB.QueryRow(
		"SELECT token_hash, user_id, created_at, last_seen_at, expires_at FROM session WHERE token_hash = ? AND expires_at > ?;",
		tokenHash, nowMs,
	)
	s := models.Session{}
	if err := row.Scan(&s.TokenHash, &s.UserID, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *AuthRepo) TouchSession(tokenHash string, lastSeenAt, expiresAt int64) error {
	_, err := r.DB.Exec(
		"UPDATE session SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?;",
		lastSeenAt, expiresAt, tokenHash,
	)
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

// ChangePasswordAndRotateSession atomically confirms the requesting session is
// still active and the user's password hash has not changed concurrently, then
// updates the password hash, revokes all of the user's sessions, and inserts
// the replacement session. Returns updated=false if the session or password
// hash became stale before commit.
func (r *AuthRepo) ChangePasswordAndRotateSession(
	userID int,
	expectedPasswordHash string,
	newPasswordHash string,
	currentSessionHash string,
	nowMs int64,
	newSession models.Session,
) (bool, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	err = tx.QueryRow(
		"SELECT 1 FROM session WHERE token_hash = ? AND user_id = ? AND expires_at > ?;",
		currentSessionHash, userID, nowMs,
	).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	res, err := tx.Exec(
		"UPDATE user SET password_hash = ? WHERE id = ? AND password_hash = ?;",
		newPasswordHash, userID, expectedPasswordHash,
	)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected != 1 {
		return false, nil
	}

	if _, err := tx.Exec("DELETE FROM session WHERE user_id = ?;", userID); err != nil {
		return false, err
	}
	if _, err := tx.Exec("DELETE FROM api_token WHERE user_id = ?;", userID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(
		"UPDATE oauth_token SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL;",
		nowMs, userID,
	); err != nil {
		return false, err
	}

	if _, err := tx.Exec(
		"INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?);",
		newSession.TokenHash, newSession.UserID, newSession.CreatedAt, newSession.LastSeenAt, newSession.ExpiresAt,
	); err != nil {
		return false, err
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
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
	rows, err := r.DB.Query(
		"SELECT at FROM login_attempt WHERE ip = ? AND reason = 'bad_credentials' AND at > ? ORDER BY at DESC;",
		ip, sinceMs,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var times []int64
	for rows.Next() {
		var at int64
		if err := rows.Scan(&at); err != nil {
			return nil, err
		}
		times = append(times, at)
	}
	return times, rows.Err()
}

// RecentAccountFailuresSinceSuccess returns timestamps (newest first) of
// bad_credentials attempts for account since sinceMs that happened strictly
// after the account's most recent successful login.
func (r *AuthRepo) RecentAccountFailuresSinceSuccess(account string, sinceMs int64) ([]int64, error) {
	rows, err := r.DB.Query(`
		SELECT at FROM login_attempt
		WHERE account = ?
		  AND reason = 'bad_credentials'
		  AND at > ?
		  AND id > COALESCE((SELECT MAX(id) FROM login_attempt WHERE account = ? AND success = 1), 0)
		ORDER BY at DESC;`,
		account, sinceMs, account,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var times []int64
	for rows.Next() {
		var at int64
		if err := rows.Scan(&at); err != nil {
			return nil, err
		}
		times = append(times, at)
	}
	return times, rows.Err()
}

func (r *AuthRepo) PruneOldLoginAttempts(olderThanMs int64) error {
	_, err := r.DB.Exec("DELETE FROM login_attempt WHERE at < ?;", olderThanMs)
	return err
}
