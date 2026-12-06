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

func (r *TokenRepo) ListByUser(userID int) ([]models.APIToken, error) {
	rows, err := r.DB.Query(`
		SELECT id, user_id, name, token_prefix, created_at, last_used_at, expires_at
		FROM api_token
		WHERE user_id = ?
		ORDER BY created_at DESC, id DESC;`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tokens := []models.APIToken{}
	for rows.Next() {
		var t models.APIToken
		var lastUsed, expires sql.NullInt64
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.TokenPrefix, &t.CreatedAt, &lastUsed, &expires); err != nil {
			return nil, err
		}
		if lastUsed.Valid {
			v := lastUsed.Int64
			t.LastUsedAt = &v
		}
		if expires.Valid {
			v := expires.Int64
			t.ExpiresAt = &v
		}
		tokens = append(tokens, t)
	}
	return tokens, rows.Err()
}

func (r *TokenRepo) ListAll() ([]models.APIToken, error) {
	rows, err := r.DB.Query(`
		SELECT id, user_id, name, token_prefix, created_at, last_used_at, expires_at
		FROM api_token
		ORDER BY created_at DESC, id DESC;`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tokens := []models.APIToken{}
	for rows.Next() {
		var t models.APIToken
		var lastUsed, expires sql.NullInt64
		if err := rows.Scan(&t.ID, &t.UserID, &t.Name, &t.TokenPrefix, &t.CreatedAt, &lastUsed, &expires); err != nil {
			return nil, err
		}
		if lastUsed.Valid {
			v := lastUsed.Int64
			t.LastUsedAt = &v
		}
		if expires.Valid {
			v := expires.Int64
			t.ExpiresAt = &v
		}
		tokens = append(tokens, t)
	}
	return tokens, rows.Err()
}

func (r *TokenRepo) FindByHash(tokenHash string) (*models.APIToken, error) {
	row := r.DB.QueryRow(`
		SELECT id, user_id, name, token_prefix, token_hash, created_at, last_used_at, expires_at
		FROM api_token
		WHERE token_hash = ?;`,
		tokenHash,
	)
	var t models.APIToken
	var lastUsed, expires sql.NullInt64
	if err := row.Scan(&t.ID, &t.UserID, &t.Name, &t.TokenPrefix, &t.TokenHash, &t.CreatedAt, &lastUsed, &expires); err != nil {
		return nil, err
	}
	if lastUsed.Valid {
		v := lastUsed.Int64
		t.LastUsedAt = &v
	}
	if expires.Valid {
		v := expires.Int64
		t.ExpiresAt = &v
	}
	return &t, nil
}

func (r *TokenRepo) Touch(id int, nowMs int64) error {
	_, err := r.DB.Exec("UPDATE api_token SET last_used_at = ? WHERE id = ?;", nowMs, id)
	return err
}

func (r *TokenRepo) DeleteForUser(userID, id int) (bool, error) {
	res, err := r.DB.Exec("DELETE FROM api_token WHERE id = ? AND user_id = ?;", id, userID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (r *TokenRepo) DeleteByID(id int) (bool, error) {
	res, err := r.DB.Exec("DELETE FROM api_token WHERE id = ?;", id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
