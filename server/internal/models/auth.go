package models

type User struct {
	ID           int    `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"-"`
	Theme        string `json:"theme"`
	CreatedAt    string `json:"createdAt"`
}

type Session struct {
	TokenHash  string
	UserID     int
	CreatedAt  int64
	LastSeenAt int64
	ExpiresAt  int64
}

type LoginAttempt struct {
	ID      int
	At      int64
	IP      string
	Account string
	UserID  *int
	Success bool
	Reason  string
}
