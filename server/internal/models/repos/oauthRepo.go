package repos

import (
	"database/sql"
	"encoding/json"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

type OAuthRepo struct {
	DB *sql.DB
}

func (r *OAuthRepo) CreateClient(c models.OAuthClient) error {
	urisJSON, err := json.Marshal(c.RedirectURIs)
	if err != nil {
		return err
	}
	_, err = r.DB.Exec(`
		INSERT INTO oauth_client (client_id, client_name, redirect_uris, token_endpoint_auth_method, created_at)
		VALUES (?, ?, ?, ?, ?);`,
		c.ClientID, c.ClientName, string(urisJSON), c.TokenEndpointAuthMethod, c.CreatedAt,
	)
	return err
}

func (r *OAuthRepo) FindClient(clientID string) (*models.OAuthClient, error) {
	return queryOne(r.DB, func(s rowScanner, c *models.OAuthClient) error {
		var urisRaw string
		var lastUsed sql.NullInt64
		if err := s.Scan(&c.ClientID, &c.ClientName, &urisRaw, &c.TokenEndpointAuthMethod, &c.CreatedAt, &lastUsed); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(urisRaw), &c.RedirectURIs); err != nil {
			return err
		}
		c.LastUsedAt = nullInt64Ptr(lastUsed)
		return nil
	}, `
		SELECT client_id, client_name, redirect_uris, token_endpoint_auth_method, created_at, last_used_at
		FROM oauth_client
		WHERE client_id = ?;`,
		clientID,
	)
}

func (r *OAuthRepo) CountClients() (int, error) {
	var count int
	err := r.DB.QueryRow("SELECT COUNT(*) FROM oauth_client;").Scan(&count)
	return count, err
}

func (r *OAuthRepo) TouchClient(clientID string, nowMs int64) error {
	_, err := r.DB.Exec("UPDATE oauth_client SET last_used_at = ? WHERE client_id = ?;", nowMs, clientID)
	return err
}

// PruneStaleClients removes OAuth clients that have no live tokens or unexpired
// auth codes and are either:
//   - unused since registration and created before unauthCutoffMs, or
//   - last used before unusedCutoffMs.
func (r *OAuthRepo) PruneStaleClients(unusedCutoffMs, unauthCutoffMs, nowMs int64) error {
	_, err := r.DB.Exec(`
		DELETE FROM oauth_client
		WHERE (
		    (last_used_at IS NULL AND created_at < ?)
		    OR COALESCE(last_used_at, created_at) < ?
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM oauth_token t
		      WHERE t.client_id = oauth_client.client_id
		        AND t.revoked_at IS NULL
		        AND t.rotated_at IS NULL
		        AND t.refresh_expires_at > ?
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM oauth_auth_code c
		      WHERE c.client_id = oauth_client.client_id
		        AND c.expires_at > ?
		        AND c.used_at IS NULL
		  );`,
		unauthCutoffMs, unusedCutoffMs, nowMs, nowMs,
	)
	return err
}

// PruneDeadTokens deletes revoked, rotated, or refresh-expired token rows whose
// retention window (retentionCutoffMs) has passed.
func (r *OAuthRepo) PruneDeadTokens(retentionCutoffMs int64) error {
	_, err := r.DB.Exec(`
		DELETE FROM oauth_token
		WHERE (revoked_at IS NOT NULL AND revoked_at < ?)
		   OR (rotated_at IS NOT NULL AND rotated_at < ?)
		   OR (refresh_expires_at < ?);`,
		retentionCutoffMs, retentionCutoffMs, retentionCutoffMs,
	)
	return err
}

func (r *OAuthRepo) CreateAuthCode(code models.OAuthAuthCode) error {
	_, err := r.DB.Exec(`
		INSERT INTO oauth_auth_code (
			code_hash, family_id, client_id, user_id, redirect_uri,
			code_challenge, code_challenge_method, scope, resource,
			created_at, expires_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);`,
		code.CodeHash, code.FamilyID, code.ClientID, code.UserID, code.RedirectURI,
		code.CodeChallenge, code.CodeChallengeMethod, code.Scope, code.Resource,
		code.CreatedAt, code.ExpiresAt,
	)
	return err
}

// ConsumeAuthCode atomically marks an unused, unexpired auth code as used and
// returns it. If the code was already used, it returns (code, true, nil) so the
// service can revoke the associated token family per OAuth 2.1 §4.1.3.
func (r *OAuthRepo) ConsumeAuthCode(codeHash string, nowMs int64) (*models.OAuthAuthCode, bool, error) {
	var c models.OAuthAuthCode
	alreadyUsed := false
	err := withTx(r.DB, func(tx *sql.Tx) error {
		var usedAt sql.NullInt64
		err := tx.QueryRow(`
			SELECT code_hash, COALESCE(family_id, ''), client_id, user_id, redirect_uri,
			       code_challenge, code_challenge_method, COALESCE(scope, ''), COALESCE(resource, ''),
			       created_at, expires_at, used_at
			FROM oauth_auth_code
			WHERE code_hash = ?;`,
			codeHash,
		).Scan(
			&c.CodeHash, &c.FamilyID, &c.ClientID, &c.UserID, &c.RedirectURI,
			&c.CodeChallenge, &c.CodeChallengeMethod, &c.Scope, &c.Resource,
			&c.CreatedAt, &c.ExpiresAt, &usedAt,
		)
		if err != nil {
			return err
		}
		if usedAt.Valid {
			c.UsedAt = nullInt64Ptr(usedAt)
			alreadyUsed = true
			return nil
		}
		if c.ExpiresAt <= nowMs {
			return sql.ErrNoRows
		}

		n, err := execAffected(
			tx,
			"UPDATE oauth_auth_code SET used_at = ? WHERE code_hash = ? AND used_at IS NULL;",
			nowMs, codeHash,
		)
		if err != nil {
			return err
		}
		if n != 1 {
			alreadyUsed = true
			return nil
		}
		c.UsedAt = &nowMs
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return &c, alreadyUsed, nil
}

func (r *OAuthRepo) PruneExpiredAuthCodes(nowMs int64) error {
	_, err := r.DB.Exec("DELETE FROM oauth_auth_code WHERE expires_at <= ?;", nowMs)
	return err
}

func (r *OAuthRepo) CreateToken(t models.OAuthToken) (*models.OAuthToken, error) {
	var id int
	err := r.DB.QueryRow(`
		INSERT INTO oauth_token (
			family_id, client_id, user_id,
			access_token_hash, refresh_token_hash,
			scope, resource, created_at,
			access_expires_at, refresh_expires_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id;`,
		t.FamilyID, t.ClientID, t.UserID,
		t.AccessTokenHash, t.RefreshTokenHash,
		t.Scope, t.Resource, t.CreatedAt,
		t.AccessExpiresAt, t.RefreshExpiresAt,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	t.ID = id
	return &t, nil
}

func scanOAuthToken(s rowScanner, t *models.OAuthToken) error {
	var lastUsed, rotatedAt, revokedAt sql.NullInt64
	if err := s.Scan(
		&t.ID, &t.FamilyID, &t.ClientID, &t.UserID,
		&t.AccessTokenHash, &t.RefreshTokenHash,
		&t.Scope, &t.Resource, &t.CreatedAt, &lastUsed,
		&t.AccessExpiresAt, &t.RefreshExpiresAt, &rotatedAt, &revokedAt,
	); err != nil {
		return err
	}
	t.LastUsedAt = nullInt64Ptr(lastUsed)
	t.RotatedAt = nullInt64Ptr(rotatedAt)
	t.RevokedAt = nullInt64Ptr(revokedAt)
	return nil
}

const oauthTokenColumns = `
	id, family_id, client_id, user_id,
	access_token_hash, refresh_token_hash,
	COALESCE(scope, ''), COALESCE(resource, ''), created_at, last_used_at,
	access_expires_at, refresh_expires_at, rotated_at, revoked_at`

func (r *OAuthRepo) FindTokenByAccessHash(accessHash string) (*models.OAuthToken, error) {
	return queryOne(r.DB, scanOAuthToken, "SELECT "+oauthTokenColumns+" FROM oauth_token WHERE access_token_hash = ?;", accessHash)
}

func (r *OAuthRepo) FindTokenByRefreshHash(refreshHash string) (*models.OAuthToken, error) {
	return queryOne(r.DB, scanOAuthToken, "SELECT "+oauthTokenColumns+" FROM oauth_token WHERE refresh_token_hash = ?;", refreshHash)
}

func (r *OAuthRepo) TouchToken(id int, nowMs int64) error {
	_, err := r.DB.Exec("UPDATE oauth_token SET last_used_at = ? WHERE id = ?;", nowMs, id)
	return err
}

// RotateToken atomically marks oldID as rotated and inserts replacement within
// the same token family. Returns false if oldID was already rotated or revoked.
func (r *OAuthRepo) RotateToken(oldID int, nowMs int64, replacement models.OAuthToken) (*models.OAuthToken, bool, error) {
	rotated := false
	err := withTx(r.DB, func(tx *sql.Tx) error {
		n, err := execAffected(
			tx,
			"UPDATE oauth_token SET rotated_at = ? WHERE id = ? AND rotated_at IS NULL AND revoked_at IS NULL;",
			nowMs, oldID,
		)
		if err != nil || n != 1 {
			return err
		}
		if err := tx.QueryRow(`
			INSERT INTO oauth_token (
				family_id, client_id, user_id,
				access_token_hash, refresh_token_hash,
				scope, resource, created_at,
				access_expires_at, refresh_expires_at
			)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			RETURNING id;`,
			replacement.FamilyID, replacement.ClientID, replacement.UserID,
			replacement.AccessTokenHash, replacement.RefreshTokenHash,
			replacement.Scope, replacement.Resource, replacement.CreatedAt,
			replacement.AccessExpiresAt, replacement.RefreshExpiresAt,
		).Scan(&replacement.ID); err != nil {
			return err
		}
		rotated = true
		return nil
	})
	if err != nil || !rotated {
		return nil, false, err
	}
	return &replacement, true, nil
}

func (r *OAuthRepo) RevokeFamily(familyID string, nowMs int64) error {
	_, err := r.DB.Exec(
		"UPDATE oauth_token SET revoked_at = ? WHERE family_id = ? AND revoked_at IS NULL;",
		nowMs, familyID,
	)
	return err
}

func (r *OAuthRepo) RevokeByUserAndClient(userID int, clientID string, nowMs int64) (int, error) {
	return execAffected(
		r.DB,
		"UPDATE oauth_token SET revoked_at = ? WHERE user_id = ? AND client_id = ? AND revoked_at IS NULL;",
		nowMs, userID, clientID,
	)
}

// ListActiveGrantsForUser returns one summary row per OAuth client that has at
// least one active (non-revoked, non-rotated, non-expired refresh) token for userID.
func (r *OAuthRepo) ListActiveGrantsForUser(userID int, nowMs int64) ([]models.OAuthGrantSummary, error) {
	return queryRows(r.DB, func(s rowScanner, g *models.OAuthGrantSummary) error {
		var lastUsed sql.NullInt64
		if err := s.Scan(&g.ClientID, &g.ClientName, &g.Scope, &g.CreatedAt, &lastUsed); err != nil {
			return err
		}
		g.LastUsedAt = nullInt64Ptr(lastUsed)
		return nil
	}, `
		SELECT
			c.client_id,
			c.client_name,
			COALESCE(MAX(t.scope), ''),
			MIN(t.created_at),
			MAX(t.last_used_at)
		FROM oauth_token t
		INNER JOIN oauth_client c ON c.client_id = t.client_id
		WHERE t.user_id = ?
		  AND t.revoked_at IS NULL
		  AND t.rotated_at IS NULL
		  AND t.refresh_expires_at > ?
		GROUP BY c.client_id, c.client_name
		ORDER BY COALESCE(MAX(t.last_used_at), MAX(t.created_at)) DESC;`,
		userID, nowMs,
	)
}
