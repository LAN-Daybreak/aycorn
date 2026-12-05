package services

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	mathrand "math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

const (
	SessionIdleDuration     = 30 * 24 * time.Hour
	SessionAbsoluteDuration = 90 * 24 * time.Hour
	SessionTouchInterval    = 10 * time.Minute
	SessionTokenBytes       = 32

	KeepAttemptsDuration        = 30 * 24 * time.Hour
	PruneAttemptsInterval       = time.Hour
	MaxConcurrentPasswordChecks = 4
	RateLimitMax                = 20
	RateLimitWindow             = time.Minute
	RateLimitMaxTrackedIPs      = 10_000
)

type lockRule struct {
	failures int
	window   time.Duration
	lock     time.Duration
}

var (
	ipLockRule           = lockRule{failures: 10, window: 15 * time.Minute, lock: 15 * time.Minute}
	accountShortLockRule = lockRule{failures: 5, window: 15 * time.Minute, lock: 15 * time.Minute}
	accountLongLockRule  = lockRule{failures: 20, window: 24 * time.Hour, lock: 24 * time.Hour}
)

var (
	ErrDuplicateEmail       = errors.New("an account with this email already exists")
	ErrInvalidCredentials   = errors.New("Wrong email or password.")
	ErrInvalidInput         = errors.New("Enter your email and password.")
	ErrPasswordTooLong      = errors.New("Wrong email or password.")
	ErrUnauthorized         = errors.New("Please sign in.")
	ErrWrongCurrentPassword = errors.New("Current password is incorrect.")
	ErrPasswordUnchanged    = errors.New("New password must be different from your current password.")
)

// PasswordPolicyError signals that a proposed password violated the password
// policy. Handlers map this to HTTP 400 with Message.
type PasswordPolicyError struct {
	Message string
}

func (e *PasswordPolicyError) Error() string { return e.Message }

// LockError signals that a login attempt was rejected due to an IP or account
// lockout. Handlers map this to HTTP 429 with a Retry-After header.
type LockError struct {
	Reason            string
	UntilMs           int64
	RetryAfterSeconds int
	Message           string
}

func (e *LockError) Error() string { return e.Message }

// RateLimitError signals that a login attempt hit an in-memory flood guard
// (per-IP request rate or concurrent password hash cap).
type RateLimitError struct {
	RetryAfterSeconds int
	Message           string
}

func (e *RateLimitError) Error() string { return e.Message }

type AuthService struct {
	AuthRepo *repos.AuthRepo

	// Now returns the current time. Defaults to time.Now; overridden in tests.
	Now func() time.Time
	// FailureDelay sleeps between 0.5–1.0 s on failed login attempts.
	// Defaults to defaultFailureDelay; overridden in unit tests for speed.
	FailureDelay func()

	dummyOnce sync.Once
	dummyHash string

	rateMu   sync.Mutex
	rateHits map[string][]int64

	hashSemOnce sync.Once
	hashSem     chan struct{}

	pruneMu     sync.Mutex
	lastPruneMs int64
}

func NewAuthService(repo *repos.AuthRepo) *AuthService {
	s := &AuthService{
		AuthRepo: repo,
		Now:      time.Now,
		FailureDelay: func() {
			defaultFailureDelay()
		},
		rateHits: make(map[string][]int64),
		hashSem:  make(chan struct{}, MaxConcurrentPasswordChecks),
	}
	// Precompute dummy hash eagerly so the first login for an unknown email
	// doesn't pay an extra scrypt call.
	s.getDummyHash()
	return s
}

func defaultFailureDelay() {
	ms := 500 + mathrand.IntN(501)
	time.Sleep(time.Duration(ms) * time.Millisecond)
}

func (s *AuthService) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *AuthService) failureDelay() {
	if s.FailureDelay != nil {
		s.FailureDelay()
		return
	}
	defaultFailureDelay()
}

func (s *AuthService) getDummyHash() string {
	s.dummyOnce.Do(func() {
		buf := make([]byte, 16)
		_, _ = rand.Read(buf)
		h, err := HashPassword(hex.EncodeToString(buf))
		if err != nil {
			panic(fmt.Sprintf("failed to compute dummy password hash: %v", err))
		}
		s.dummyHash = h
	})
	return s.dummyHash
}

func (s *AuthService) getHashSem() chan struct{} {
	s.hashSemOnce.Do(func() {
		if s.hashSem == nil {
			s.hashSem = make(chan struct{}, MaxConcurrentPasswordChecks)
		}
	})
	return s.hashSem
}

func (s *AuthService) withPasswordSlot(fn func() bool) (ok bool, acquired bool) {
	sem := s.getHashSem()
	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
		return fn(), true
	default:
		return false, false
	}
}

// HashToken returns the hex-encoded SHA-256 digest of a raw session token.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func generateSessionToken() (string, error) {
	buf := make([]byte, SessionTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// UserCount returns the number of user accounts in the database.
func (s *AuthService) UserCount() (int, error) {
	return s.AuthRepo.CountUsers()
}

// UserExistsByEmail reports whether an account with this email already exists.
func (s *AuthService) UserExistsByEmail(email string) (bool, error) {
	norm := NormalizeEmail(email)
	_, err := s.AuthRepo.FindUserByEmail(norm)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// CreateUser validates email and password policy, hashes the password with
// scrypt, and inserts a new user row. Returns ErrDuplicateEmail if taken.
func (s *AuthService) CreateUser(email, name, password string) (*models.User, error) {
	normEmail := NormalizeEmail(email)
	if err := ValidateEmail(normEmail); err != nil {
		return nil, err
	}
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		trimmedName = strings.Split(normEmail, "@")[0]
	}
	if err := ValidatePassword(password, normEmail, trimmedName); err != nil {
		return nil, err
	}

	exists, err := s.UserExistsByEmail(normEmail)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, ErrDuplicateEmail
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	user, err := s.AuthRepo.CreateUser(normEmail, trimmedName, hash)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, ErrDuplicateEmail
		}
		return nil, err
	}
	return user, nil
}

// AllowRequest enforces the in-memory flood guard of 20 sign-in requests per
// minute per IP. Rejected floods never extend the window or grow tracked maps.
func (s *AuthService) AllowRequest(ip string) bool {
	nowMs := s.now().UnixMilli()
	windowMs := RateLimitWindow.Milliseconds()

	s.rateMu.Lock()
	defer s.rateMu.Unlock()

	if s.rateHits == nil {
		s.rateHits = make(map[string][]int64)
	}

	prev := s.rateHits[ip]
	recent := prev[:0]
	for _, t := range prev {
		if nowMs-t < windowMs {
			recent = append(recent, t)
		}
	}
	if len(recent) >= RateLimitMax {
		s.rateHits[ip] = recent
		return false
	}
	if _, exists := s.rateHits[ip]; !exists && len(s.rateHits) >= RateLimitMaxTrackedIPs {
		for key, times := range s.rateHits {
			if len(times) == 0 || nowMs-times[len(times)-1] >= windowMs {
				delete(s.rateHits, key)
			}
		}
		if len(s.rateHits) >= RateLimitMaxTrackedIPs {
			return false
		}
	}
	recent = append(recent, nowMs)
	s.rateHits[ip] = recent
	return true
}

func lockedUntilFromTimes(times []int64, rule lockRule, nowMs int64) int64 {
	if len(times) < rule.failures {
		return 0
	}
	windowMs := rule.window.Milliseconds()
	lockMs := rule.lock.Milliseconds()
	// times is sorted DESC. Any N failures spanning <= window form a qualifying
	// run locking until latest + lock; scanning newest-first finds the latest expiry.
	for i := 0; i+rule.failures <= len(times); i++ {
		latest := times[i]
		if latest+lockMs <= nowMs {
			return 0
		}
		oldest := times[i+rule.failures-1]
		if latest-oldest <= windowMs {
			return latest + lockMs
		}
	}
	return 0
}

func formatLockMessage(untilMs, nowMs int64) string {
	remainingMs := untilMs - nowMs
	mins := int(math.Ceil(float64(remainingMs) / float64(time.Minute.Milliseconds())))
	if mins < 1 {
		mins = 1
	}
	var wait string
	switch {
	case mins >= 90:
		hours := int(math.Round(float64(mins) / 60.0))
		wait = fmt.Sprintf("%d hours", hours)
	case mins == 1:
		wait = "a minute"
	default:
		wait = fmt.Sprintf("%d minutes", mins)
	}
	return fmt.Sprintf("Too many sign-in attempts. Please try again in %s.", wait)
}

func retryAfterSeconds(untilMs, nowMs int64) int {
	secs := int(math.Ceil(float64(untilMs-nowMs) / 1000.0))
	if secs < 1 {
		return 1
	}
	return secs
}

// CheckLock checks whether the IP or normalized account is currently locked.
func (s *AuthService) CheckLock(ip, account string) (*LockError, error) {
	nowMs := s.now().UnixMilli()

	ipLookbackMs := (ipLockRule.window + ipLockRule.lock).Milliseconds()
	ipTimes, err := s.AuthRepo.RecentIPFailures(ip, nowMs-ipLookbackMs)
	if err != nil {
		return nil, err
	}
	if until := lockedUntilFromTimes(ipTimes, ipLockRule, nowMs); until > 0 {
		return &LockError{
			Reason:            "locked_ip",
			UntilMs:           until,
			RetryAfterSeconds: retryAfterSeconds(until, nowMs),
			Message:           formatLockMessage(until, nowMs),
		}, nil
	}

	acctLookbackMs := max(
		(accountShortLockRule.window + accountShortLockRule.lock).Milliseconds(),
		(accountLongLockRule.window + accountLongLockRule.lock).Milliseconds(),
	)
	acctTimes, err := s.AuthRepo.RecentAccountFailuresSinceSuccess(account, nowMs-acctLookbackMs)
	if err != nil {
		return nil, err
	}

	acctUntil := lockedUntilFromTimes(acctTimes, accountShortLockRule, nowMs)
	if longUntil := lockedUntilFromTimes(acctTimes, accountLongLockRule, nowMs); longUntil > acctUntil {
		acctUntil = longUntil
	}
	if acctUntil > 0 {
		return &LockError{
			Reason:            "locked_account",
			UntilMs:           acctUntil,
			RetryAfterSeconds: retryAfterSeconds(acctUntil, nowMs),
			Message:           formatLockMessage(acctUntil, nowMs),
		}, nil
	}

	return nil, nil
}

func (s *AuthService) recordAttempt(a models.LoginAttempt) error {
	nowMs := s.now().UnixMilli()
	a.At = nowMs
	if err := s.AuthRepo.InsertLoginAttempt(a); err != nil {
		return err
	}

	s.pruneMu.Lock()
	shouldPrune := nowMs-s.lastPruneMs > PruneAttemptsInterval.Milliseconds()
	if shouldPrune {
		s.lastPruneMs = nowMs
	}
	s.pruneMu.Unlock()

	if shouldPrune {
		_ = s.AuthRepo.PruneOldLoginAttempts(nowMs - KeepAttemptsDuration.Milliseconds())
	}
	return nil
}

// Login authenticates an email+password pair, enforcing rate limits, lockouts,
// constant-work verification for unknown emails, and failure delays.
// On success it creates a new session and returns the user, raw token, and cookie max-age.
func (s *AuthService) Login(ip, rawEmail, password string) (*models.User, string, time.Duration, error) {
	if !s.AllowRequest(ip) {
		return nil, "", 0, &RateLimitError{
			RetryAfterSeconds: 60,
			Message:           "Too many sign-in attempts. Please try again in a minute.",
		}
	}

	if strings.TrimSpace(rawEmail) == "" || password == "" {
		return nil, "", 0, ErrInvalidInput
	}
	if len(password) > MaxPasswordLength {
		return nil, "", 0, ErrPasswordTooLong
	}

	account := NormalizeEmail(rawEmail)

	user, err := s.AuthRepo.FindUserByEmail(account)
	if errors.Is(err, sql.ErrNoRows) {
		user = nil
	} else if err != nil {
		return nil, "", 0, err
	}

	var userID *int
	if user != nil {
		id := user.ID
		userID = &id
	}

	lock, err := s.CheckLock(ip, account)
	if err != nil {
		return nil, "", 0, err
	}
	if lock != nil {
		if err := s.recordAttempt(models.LoginAttempt{
			IP:      ip,
			Account: account,
			UserID:  userID,
			Success: false,
			Reason:  lock.Reason,
		}); err != nil {
			return nil, "", 0, err
		}
		s.failureDelay()
		return nil, "", 0, lock
	}

	hashToCheck := s.getDummyHash()
	if user != nil {
		hashToCheck = user.PasswordHash
	}

	ok, acquired := s.withPasswordSlot(func() bool {
		return VerifyPassword(password, hashToCheck)
	})
	if !acquired {
		return nil, "", 0, &RateLimitError{
			RetryAfterSeconds: 5,
			Message:           "Server is busy. Please try again in a moment.",
		}
	}

	if user == nil || !ok {
		if err := s.recordAttempt(models.LoginAttempt{
			IP:      ip,
			Account: account,
			UserID:  userID,
			Success: false,
			Reason:  "bad_credentials",
		}); err != nil {
			return nil, "", 0, err
		}
		s.failureDelay()
		return nil, "", 0, ErrInvalidCredentials
	}

	token, err := generateSessionToken()
	if err != nil {
		return nil, "", 0, err
	}
	nowMs := s.now().UnixMilli()
	expiresAt := nowMs + SessionIdleDuration.Milliseconds()
	created, err := s.AuthRepo.CreateSessionIfPasswordHashMatches(models.Session{
		TokenHash:  HashToken(token),
		UserID:     user.ID,
		CreatedAt:  nowMs,
		LastSeenAt: nowMs,
		ExpiresAt:  expiresAt,
	}, user.PasswordHash)
	if err != nil {
		return nil, "", 0, err
	}
	if !created {
		if err := s.recordAttempt(models.LoginAttempt{
			IP:      ip,
			Account: account,
			UserID:  userID,
			Success: false,
			Reason:  "bad_credentials",
		}); err != nil {
			return nil, "", 0, err
		}
		s.failureDelay()
		return nil, "", 0, ErrInvalidCredentials
	}

	// Best-effort: the session is already committed, so clear prior account
	// failure counters and prune expired sessions without dropping the response.
	_ = s.recordAttempt(models.LoginAttempt{
		IP:      ip,
		Account: account,
		UserID:  userID,
		Success: true,
		Reason:  "ok",
	})
	_ = s.AuthRepo.DeleteExpiredSessions(nowMs)

	return user, token, SessionIdleDuration, nil
}

// ValidateSession verifies a raw session cookie token against the DB and
// enforces both the 30-day idle and 90-day absolute expiry independently of
// expires_at. When last_seen_at is older than SessionTouchInterval, it slides
// expires_at forward (clamped to the absolute expiry) and returns refreshed=true
// along with the remaining max-age for re-issuing the cookie.
func (s *AuthService) ValidateSession(rawToken string) (user *models.User, refreshed bool, remaining time.Duration, err error) {
	if rawToken == "" {
		return nil, false, 0, ErrUnauthorized
	}
	hash := HashToken(rawToken)
	nowMs := s.now().UnixMilli()

	sess, err := s.AuthRepo.FindSessionByHash(hash, nowMs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, 0, ErrUnauthorized
	}
	if err != nil {
		return nil, false, 0, err
	}

	user, err = s.AuthRepo.FindUserByID(sess.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, 0, ErrUnauthorized
	}
	if err != nil {
		return nil, false, 0, err
	}

	absoluteExpiry := sess.CreatedAt + SessionAbsoluteDuration.Milliseconds()
	idleExpiry := sess.LastSeenAt + SessionIdleDuration.Milliseconds()
	if sess.CreatedAt <= 0 || sess.LastSeenAt <= 0 || absoluteExpiry <= nowMs || idleExpiry <= nowMs {
		return nil, false, 0, ErrUnauthorized
	}

	if nowMs-sess.LastSeenAt > SessionTouchInterval.Milliseconds() {
		newExpiry := nowMs + SessionIdleDuration.Milliseconds()
		if newExpiry > absoluteExpiry {
			newExpiry = absoluteExpiry
		}
		if err := s.AuthRepo.TouchSession(hash, nowMs, newExpiry); err != nil {
			return nil, false, 0, err
		}
		return user, true, time.Duration(newExpiry-nowMs) * time.Millisecond, nil
	}

	return user, false, 0, nil
}

// Logout deletes the session associated with rawToken if present.
func (s *AuthService) Logout(rawToken string) error {
	if rawToken == "" {
		return nil
	}
	return s.AuthRepo.DeleteSession(HashToken(rawToken))
}

// ChangePassword verifies currentPassword against the user's stored hash
// (enforcing the same rate limits, lockouts, and failure delays as Login),
// validates nextPassword against the password policy and ensures it differs
// from currentPassword, then atomically updates the hash, revokes all sessions
// for the user, and issues a fresh session token for the requesting browser.
func (s *AuthService) ChangePassword(
	ip string,
	userID int,
	currentSessionToken string,
	currentPassword string,
	nextPassword string,
) (string, time.Duration, error) {
	if !s.AllowRequest(ip) {
		return "", 0, &RateLimitError{
			RetryAfterSeconds: 60,
			Message:           "Too many attempts. Please try again in a minute.",
		}
	}

	if currentSessionToken == "" {
		return "", 0, ErrUnauthorized
	}

	user, err := s.AuthRepo.FindUserByID(userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, ErrUnauthorized
	}
	if err != nil {
		return "", 0, err
	}

	account := NormalizeEmail(user.Email)
	uid := user.ID

	lock, err := s.CheckLock(ip, account)
	if err != nil {
		return "", 0, err
	}
	if lock != nil {
		if err := s.recordAttempt(models.LoginAttempt{
			IP:      ip,
			Account: account,
			UserID:  &uid,
			Success: false,
			Reason:  lock.Reason,
		}); err != nil {
			return "", 0, err
		}
		s.failureDelay()
		return "", 0, lock
	}

	if currentPassword == "" {
		return "", 0, ErrWrongCurrentPassword
	}
	if len(currentPassword) > MaxPasswordLength {
		if err := s.recordAttempt(models.LoginAttempt{
			IP:      ip,
			Account: account,
			UserID:  &uid,
			Success: false,
			Reason:  "bad_credentials",
		}); err != nil {
			return "", 0, err
		}
		s.failureDelay()
		return "", 0, ErrWrongCurrentPassword
	}

	ok, acquired := s.withPasswordSlot(func() bool {
		return VerifyPassword(currentPassword, user.PasswordHash)
	})
	if !acquired {
		return "", 0, &RateLimitError{
			RetryAfterSeconds: 5,
			Message:           "Server is busy. Please try again in a moment.",
		}
	}
	if !ok {
		if err := s.recordAttempt(models.LoginAttempt{
			IP:      ip,
			Account: account,
			UserID:  &uid,
			Success: false,
			Reason:  "bad_credentials",
		}); err != nil {
			return "", 0, err
		}
		s.failureDelay()
		return "", 0, ErrWrongCurrentPassword
	}

	if nextPassword == currentPassword {
		return "", 0, ErrPasswordUnchanged
	}

	if err := ValidatePassword(nextPassword, user.Email, user.Name); err != nil {
		return "", 0, &PasswordPolicyError{Message: err.Error()}
	}

	var newHash string
	var hashErr error
	_, acquired = s.withPasswordSlot(func() bool {
		newHash, hashErr = HashPassword(nextPassword)
		return hashErr == nil
	})
	if !acquired {
		return "", 0, &RateLimitError{
			RetryAfterSeconds: 5,
			Message:           "Server is busy. Please try again in a moment.",
		}
	}
	if hashErr != nil {
		return "", 0, hashErr
	}

	newToken, err := generateSessionToken()
	if err != nil {
		return "", 0, err
	}
	nowMs := s.now().UnixMilli()
	expiresAt := nowMs + SessionIdleDuration.Milliseconds()
	updated, err := s.AuthRepo.ChangePasswordAndRotateSession(
		user.ID,
		user.PasswordHash,
		newHash,
		HashToken(currentSessionToken),
		nowMs,
		models.Session{
			TokenHash:  HashToken(newToken),
			UserID:     user.ID,
			CreatedAt:  nowMs,
			LastSeenAt: nowMs,
			ExpiresAt:  expiresAt,
		},
	)
	if err != nil {
		return "", 0, err
	}
	if !updated {
		return "", 0, ErrUnauthorized
	}

	// Best-effort: password and rotated session are already committed, so clear
	// prior failure counters and expired sessions without risking dropping the
	// new session cookie on the response.
	_ = s.recordAttempt(models.LoginAttempt{
		IP:      ip,
		Account: account,
		UserID:  &uid,
		Success: true,
		Reason:  "password_changed",
	})
	_ = s.AuthRepo.DeleteExpiredSessions(nowMs)

	return newToken, SessionIdleDuration, nil
}
