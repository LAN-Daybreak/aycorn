package repos

import (
	"database/sql"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

type TokenRepo struct {
	DB *sql.DB
}

func (r *TokenRepo) Create(t models.APIToken) (*models.APIToken, error) {
	var id int
	err := r.DB.QueryRow(`
		INSERT INTO api_token (user_id, name, token_prefix, token_hash, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)
		RETURNING id;`,
		t.UserID, t.Name, t.TokenPrefix, t.TokenHash, t.CreatedAt, t.ExpiresAt,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	t.ID = id
	return &t, nil
}

func nullInt64Ptr(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func scanAPIToken(s rowScanner, t *models.APIToken) error {
	var lastUsed, expires sql.NullInt64
	if err := s.Scan(&t.ID, &t.UserID, &t.Name, &t.TokenPrefix, &t.CreatedAt, &lastUsed, &expires); err != nil {
		return err
	}
	t.LastUsedAt = nullInt64Ptr(lastUsed)
	t.ExpiresAt = nullInt64Ptr(expires)
	return nil
}

func scanAPITokenWithHash(s rowScanner, t *models.APIToken) error {
	var lastUsed, expires sql.NullInt64
	if err := s.Scan(&t.ID, &t.UserID, &t.Name, &t.TokenPrefix, &t.TokenHash, &t.CreatedAt, &lastUsed, &expires); err != nil {
		return err
	}
	t.LastUsedAt = nullInt64Ptr(lastUsed)
	t.ExpiresAt = nullInt64Ptr(expires)
	return nil
}

func (r *TokenRepo) ListByUser(userID int) ([]models.APIToken, error) {
	return queryRows(r.DB, scanAPIToken, `
		SELECT id, user_id, name, token_prefix, created_at, last_used_at, expires_at
		FROM api_token
		WHERE user_id = ?
		ORDER BY created_at DESC, id DESC;`,
		userID,
	)
}

func (r *TokenRepo) ListAll() ([]models.APIToken, error) {
	return queryRows(r.DB, scanAPIToken, `
		SELECT id, user_id, name, token_prefix, created_at, last_used_at, expires_at
		FROM api_token
		ORDER BY created_at DESC, id DESC;`,
	)
}

func (r *TokenRepo) FindByHash(tokenHash string) (*models.APIToken, error) {
	return queryOne(r.DB, scanAPITokenWithHash, `
		SELECT id, user_id, name, token_prefix, token_hash, created_at, last_used_at, expires_at
		FROM api_token
		WHERE token_hash = ?;`,
		tokenHash,
	)
}

func (r *TokenRepo) Touch(id int, nowMs int64) error {
	_, err := r.DB.Exec("UPDATE api_token SET last_used_at = ? WHERE id = ?;", nowMs, id)
	return err
}

func (r *TokenRepo) DeleteForUser(userID, id int) (bool, error) {
	return execModified(r.DB, "DELETE FROM api_token WHERE id = ? AND user_id = ?;", id, userID)
}

func (r *TokenRepo) DeleteByID(id int) (bool, error) {
	return execModified(r.DB, "DELETE FROM api_token WHERE id = ?;", id)
}
