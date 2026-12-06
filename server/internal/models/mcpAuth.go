package models

// APIToken is a personal access token (Bearer API key) for authenticating
// against the MCP server. Only the SHA-256 hash is stored; TokenHash is never
// serialized to JSON.
type APIToken struct {
	ID          int    `json:"id"`
	UserID      int    `json:"userId"`
	Name        string `json:"name"`
	TokenPrefix string `json:"tokenPrefix"`
	TokenHash   string `json:"-"`
	CreatedAt   int64  `json:"createdAt"`
	LastUsedAt  *int64 `json:"lastUsedAt"`
	ExpiresAt   *int64 `json:"expiresAt"`
}

// CreatedAPIToken is returned once when a personal access token is minted.
type CreatedAPIToken struct {
	APIToken
	Token string `json:"token"`
}

// OAuthClient is a dynamically registered OAuth 2.1 public client.
type OAuthClient struct {
	ClientID                string   `json:"clientId"`
	ClientName              string   `json:"clientName"`
	RedirectURIs            []string `json:"redirectUris"`
	TokenEndpointAuthMethod string   `json:"tokenEndpointAuthMethod"`
	CreatedAt               int64    `json:"createdAt"`
	LastUsedAt              *int64   `json:"lastUsedAt"`
}

// OAuthAuthCode is a single-use PKCE-bound authorization code.
type OAuthAuthCode struct {
	CodeHash            string
	FamilyID            string
	ClientID            string
	UserID              int
	RedirectURI         string
	CodeChallenge       string
	CodeChallengeMethod string
	Scope               string
	Resource            string
	CreatedAt           int64
	ExpiresAt           int64
	UsedAt              *int64
}

// OAuthToken is an issued OAuth 2.1 access + refresh token pair belonging to
// a rotation family.
type OAuthToken struct {
	ID               int
	FamilyID         string
	ClientID         string
	UserID           int
	AccessTokenHash  string
	RefreshTokenHash string
	Scope            string
	Resource         string
	CreatedAt        int64
	LastUsedAt       *int64
	AccessExpiresAt  int64
	RefreshExpiresAt int64
	RotatedAt        *int64
	RevokedAt        *int64
}

// OAuthGrantSummary summarizes active OAuth tokens for a connected client so
// users can inspect and revoke access from Settings.
type OAuthGrantSummary struct {
	ClientID   string `json:"clientId"`
	ClientName string `json:"clientName"`
	Scope      string `json:"scope"`
	CreatedAt  int64  `json:"createdAt"`
	LastUsedAt *int64 `json:"lastUsedAt"`
}
