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

func (r *AuthRepo) CreateSession(s models.Session) error {
	_, err := r.DB.Exec(
		"INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?);",
		s.TokenHash, s.UserID, s.CreatedAt, s.LastSeenAt, s.ExpiresAt,
	)
	return err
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

func (r *AuthRepo) RecentIPFailures(ip string, sinceMs int64, limit int) ([]int64, error) {
	rows, err := r.DB.Query(
		"SELECT at FROM login_attempt WHERE ip = ? AND reason = 'bad_credentials' AND at > ? ORDER BY at DESC LIMIT ?;",
		ip, sinceMs, limit,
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
// bad_credentials attempts for account within the window sinceMs that happened
// strictly after the account's most recent successful login.
func (r *AuthRepo) RecentAccountFailuresSinceSuccess(account string, sinceMs int64, limit int) ([]int64, error) {
	rows, err := r.DB.Query(`
		SELECT at FROM login_attempt
		WHERE account = ?
		  AND reason = 'bad_credentials'
		  AND at > ?
		  AND id > COALESCE((SELECT MAX(id) FROM login_attempt WHERE account = ? AND success = 1), 0)
		ORDER BY at DESC
		LIMIT ?;`,
		account, sinceMs, account, limit,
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
