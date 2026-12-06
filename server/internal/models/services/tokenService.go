package services

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

const (
	APITokenPrefix        = "ayc_"
	APITokenRandomBytes   = 32
	APITokenTouchInterval = 5 * time.Minute
	MaxAPITokenNameLength = 100
	MaxAPITokenExpiryDays = 3650
)

var (
	ErrInvalidTokenName   = errors.New("token name must be between 1 and 100 characters")
	ErrInvalidTokenExpiry = errors.New("token expiration must be between 1 and 3650 days")
	ErrInvalidAPIToken    = errors.New("invalid or expired API token")
)

type TokenService struct {
	TokenRepo *repos.TokenRepo
	AuthRepo  *repos.AuthRepo
	Now       func() time.Time
}

func NewTokenService(tokenRepo *repos.TokenRepo, authRepo *repos.AuthRepo) *TokenService {
	return &TokenService{
		TokenRepo: tokenRepo,
		AuthRepo:  authRepo,
		Now:       time.Now,
	}
}

func (s *TokenService) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func hashRawToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func generatePrefixedToken(prefix string, numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// CreateToken mints a new Personal Access Token for userID and stores only its
// SHA-256 digest. The plaintext token is returned once on CreatedAPIToken.Token.
func (s *TokenService) CreateToken(userID int, name string, expiresInDays *int) (*models.CreatedAPIToken, error) {
	trimmed := strings.TrimSpace(name)
	nameLen := utf8.RuneCountInString(trimmed)
	if nameLen == 0 || nameLen > MaxAPITokenNameLength {
		return nil, ErrInvalidTokenName
	}

	now := s.now()
	nowMs := now.UnixMilli()
	var expiresAt *int64
	if expiresInDays != nil {
		days := *expiresInDays
		if days < 1 || days > MaxAPITokenExpiryDays {
			return nil, ErrInvalidTokenExpiry
		}
		exp := now.Add(time.Duration(days) * 24 * time.Hour).UnixMilli()
		expiresAt = &exp
	}

	raw, err := generatePrefixedToken(APITokenPrefix, APITokenRandomBytes)
	if err != nil {
		return nil, err
	}

	displayPrefix := raw
	if len(displayPrefix) > 12 {
		displayPrefix = displayPrefix[:12]
	}

	stored, err := s.TokenRepo.Create(models.APIToken{
		UserID:      userID,
		Name:        trimmed,
		TokenPrefix: displayPrefix,
		TokenHash:   hashRawToken(raw),
		CreatedAt:   nowMs,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		return nil, err
	}

	return &models.CreatedAPIToken{
		APIToken: *stored,
		Token:    raw,
	}, nil
}

func (s *TokenService) ListTokens(userID int) ([]models.APIToken, error) {
	return s.TokenRepo.ListByUser(userID)
}

func (s *TokenService) ListAllTokens() ([]models.APIToken, error) {
	return s.TokenRepo.ListAll()
}

func (s *TokenService) RevokeToken(userID, tokenID int) error {
	deleted, err := s.TokenRepo.DeleteForUser(userID, tokenID)
	if err != nil {
		return err
	}
	if !deleted {
		return sql.ErrNoRows
	}
	return nil
}

func (s *TokenService) RevokeTokenByID(tokenID int) error {
	deleted, err := s.TokenRepo.DeleteByID(tokenID)
	if err != nil {
		return err
	}
	if !deleted {
		return sql.ErrNoRows
	}
	return nil
}

// ValidateToken verifies a raw personal access token and returns its owning user.
func (s *TokenService) ValidateToken(raw string) (*models.User, *models.APIToken, error) {
	if !strings.HasPrefix(raw, APITokenPrefix) ||
		strings.HasPrefix(raw, OAuthAccessTokenPrefix) ||
		strings.HasPrefix(raw, OAuthRefreshTokenPrefix) {
		return nil, nil, ErrInvalidAPIToken
	}

	tok, err := s.TokenRepo.FindByHash(hashRawToken(raw))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrInvalidAPIToken
	}
	if err != nil {
		return nil, nil, err
	}

	nowMs := s.now().UnixMilli()
	if tok.ExpiresAt != nil && *tok.ExpiresAt <= nowMs {
		return nil, nil, ErrInvalidAPIToken
	}

	user, err := s.AuthRepo.FindUserByID(tok.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrInvalidAPIToken
	}
	if err != nil {
		return nil, nil, err
	}

	if tok.LastUsedAt == nil || nowMs-*tok.LastUsedAt >= APITokenTouchInterval.Milliseconds() {
		_ = s.TokenRepo.Touch(tok.ID, nowMs)
		t := nowMs
		tok.LastUsedAt = &t
	}

	return user, tok, nil
}
