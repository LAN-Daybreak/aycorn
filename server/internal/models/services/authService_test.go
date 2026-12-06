package services_test

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	_ "modernc.org/sqlite"
)

func openTestAuthDB(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })

	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("sqlite3"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.Up(db, "sql"); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	return db
}

func newTestAuthService(t *testing.T, nowFn func() time.Time) (*services.AuthService, *sql.DB) {
	t.Helper()
	db := openTestAuthDB(t)
	repo := &repos.AuthRepo{DB: db}
	svc := services.NewAuthService(repo)
	if nowFn != nil {
		svc.Now = nowFn
	}
	// Avoid 0.5-1s sleeps in unit tests (real delay has its own dedicated test).
	svc.FailureDelay = func() {}
	return svc, db
}

func TestHashAndVerifyPassword(t *testing.T) {
	pw := "red barn on maple road"
	h1, err := services.HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	h2, err := services.HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword second: %v", err)
	}
	if !strings.HasPrefix(h1, "scrypt$") {
		t.Fatalf("expected scrypt$ prefix, got %q", h1)
	}
	if len(strings.Split(h1, "$")) != 3 {
		t.Fatalf("expected 3 $-separated parts, got %q", h1)
	}
	if h1 == h2 {
		t.Fatal("expected distinct random salts for identical passwords")
	}
	if !services.VerifyPassword(pw, h1) {
		t.Fatal("expected VerifyPassword to succeed for matching password")
	}
	if services.VerifyPassword("wrong password phrase", h1) {
		t.Fatal("expected VerifyPassword to fail for wrong password")
	}
	if services.VerifyPassword(pw, "not-a-valid-hash") {
		t.Fatal("expected VerifyPassword to reject malformed hash")
	}
	if services.VerifyPassword(pw, "scrypt$abc$def") {
		t.Fatal("expected VerifyPassword to reject wrong hash length")
	}
}

func TestValidatePasswordPolicy(t *testing.T) {
	cases := []struct {
		name     string
		password string
		email    string
		userName string
		wantErr  bool
	}{
		{"valid passphrase", "red barn on maple road", "alice@example.invalid", "Alice", false},
		{"too short", "short9chr", "alice@example.invalid", "Alice", true},
		{"too long", strings.Repeat("a", 201), "alice@example.invalid", "Alice", true},
		{"common exact", "password123", "alice@example.invalid", "Alice", true},
		{"common with trailing digits/symbols", "password!!!2026", "alice@example.invalid", "Alice", true},
		{"common with leading digits", "999welcome123", "alice@example.invalid", "Alice", true},
		{"repeated character", "aaaaaaaaaaaa", "alice@example.invalid", "Alice", true},
		{"sequence digits", "1234567890extra", "alice@example.invalid", "Alice", true},
		{"sequence alpha", "abcdefghij99", "alice@example.invalid", "Alice", true},
		{"built from email local", "alice123456", "alice@example.invalid", "Someone", true},
		{"built from email close variant", "myalice99!!", "alice@example.invalid", "Someone", true},
		{"full email exact", "alice@example.invalid", "alice@example.invalid", "Someone", true},
		{"full email mixed case", "Alice@Example.Invalid", "alice@example.invalid", "Someone", true},
		{"full email with trailing digits and symbols", "alice@example.invalid2026!", "alice@example.invalid", "Someone", true},
		{"full email with leading digits and trailing symbols", "42bob@example.invalid99!", "42bob@example.invalid", "Someone", true},
		{"short local part full email with digits", "a@b.co123456", "a@b.co", "Someone", true},
		{"built from name", "antonio2026!", "user@example.invalid", "Antonio", true},
		{"too few distinct chars", "abababababab", "alice@example.invalid", "Alice", true},
		{"contains name but long unrelated phrase", "alice walked to the green creek at dusk", "alice@example.invalid", "Alice", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := services.ValidatePassword(tc.password, tc.email, tc.userName)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %q, got nil", tc.password)
			}
			if tc.wantErr {
				var policyErr *services.PasswordPolicyError
				if !errors.As(err, &policyErr) {
					t.Fatalf("expected *PasswordPolicyError for %q, got %T (%v)", tc.password, err, err)
				}
				first, _ := utf8.DecodeRuneInString(policyErr.Message)
				if !unicode.IsUpper(first) || !strings.HasSuffix(policyErr.Message, ".") {
					t.Fatalf("expected sentence-case message ending with period, got %q", policyErr.Message)
				}
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.password, err)
			}
		})
	}
}

func TestCreateUserDuplicateEmailCaseInsensitive(t *testing.T) {
	svc, _ := newTestAuthService(t, nil)

	u, err := svc.CreateUser("Alice@Example.INVALID", "Alice", "red barn on maple road")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.Email != "alice@example.invalid" {
		t.Fatalf("expected normalized lowercase email, got %q", u.Email)
	}

	_, err = svc.CreateUser("ALICE@example.invalid", "Alice Two", "green tractor by the creek")
	if !errors.Is(err, services.ErrDuplicateEmail) {
		t.Fatalf("expected ErrDuplicateEmail, got %v", err)
	}
}

func TestSessionTokenHashingAndExpiry(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, db := newTestAuthService(t, func() time.Time { return now })

	pw := "red barn on maple road"
	if _, err := svc.CreateUser("member@example.invalid", "Member", pw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	user, token, maxAge, err := svc.Login("203.0.113.1", "member@example.invalid", pw)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if user.Email != "member@example.invalid" {
		t.Fatalf("unexpected user email %q", user.Email)
	}
	if maxAge != services.SessionAbsoluteDuration {
		t.Fatalf("expected initial maxAge %v, got %v", services.SessionAbsoluteDuration, maxAge)
	}

	// Raw token must never appear in the session table; only its SHA-256 hash.
	var storedHash string
	var initialLastSeen, initialExpires int64
	if err := db.QueryRow("SELECT token_hash, last_seen_at, expires_at FROM session WHERE user_id = ?", user.ID).Scan(&storedHash, &initialLastSeen, &initialExpires); err != nil {
		t.Fatalf("query session: %v", err)
	}
	if storedHash == token {
		t.Fatal("raw session token was stored in DB instead of SHA-256 hash")
	}
	if storedHash != services.HashToken(token) {
		t.Fatalf("stored hash mismatch: got %q, want %q", storedHash, services.HashToken(token))
	}

	// Valid immediately, no touch within 10 minutes.
	gotUser, err := svc.ValidateSession(token)
	if err != nil || gotUser.ID != user.ID {
		t.Fatalf("immediate validate: user=%v err=%v", gotUser, err)
	}
	var lastSeenAfterImmediate, expiresAfterImmediate int64
	if err := db.QueryRow("SELECT last_seen_at, expires_at FROM session WHERE token_hash = ?", storedHash).Scan(&lastSeenAfterImmediate, &expiresAfterImmediate); err != nil {
		t.Fatalf("query session after immediate validate: %v", err)
	}
	if lastSeenAfterImmediate != initialLastSeen || expiresAfterImmediate != initialExpires {
		t.Fatalf("expected no touch within 10m, got last_seen=%d expires=%d", lastSeenAfterImmediate, expiresAfterImmediate)
	}

	// Touch after 15 minutes slides last_seen_at and expires_at forward in SQLite.
	now = now.Add(15 * time.Minute)
	if _, err := svc.ValidateSession(token); err != nil {
		t.Fatalf("expected validate after 15m to succeed, got %v", err)
	}
	var lastSeenAfterTouch, expiresAfterTouch int64
	if err := db.QueryRow("SELECT last_seen_at, expires_at FROM session WHERE token_hash = ?", storedHash).Scan(&lastSeenAfterTouch, &expiresAfterTouch); err != nil {
		t.Fatalf("query session after touch: %v", err)
	}
	wantExpires := now.UnixMilli() + services.SessionIdleDuration.Milliseconds()
	if lastSeenAfterTouch != now.UnixMilli() || expiresAfterTouch != wantExpires {
		t.Fatalf("expected touch to slide last_seen=%d expires=%d, got last_seen=%d expires=%d", now.UnixMilli(), wantExpires, lastSeenAfterTouch, expiresAfterTouch)
	}

	// Idle expiry (31 days) enforced even if expires_at is tampered into the future.
	futureMs := now.Add(10 * 24 * time.Hour).UnixMilli()
	staleLastSeen := now.Add(-31 * 24 * time.Hour).UnixMilli()
	if _, err := db.Exec("UPDATE session SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?", staleLastSeen, futureMs, storedHash); err != nil {
		t.Fatalf("update session: %v", err)
	}
	if _, err := svc.ValidateSession(token); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for idle session, got %v", err)
	}

	// Absolute expiry (91 days) enforced even if expires_at and last_seen_at are recent.
	oldCreated := now.Add(-91 * 24 * time.Hour).UnixMilli()
	if _, err := db.Exec("UPDATE session SET created_at = ?, last_seen_at = ?, expires_at = ? WHERE token_hash = ?", oldCreated, now.UnixMilli(), futureMs, storedHash); err != nil {
		t.Fatalf("update session: %v", err)
	}
	if _, err := svc.ValidateSession(token); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized for session past absolute limit, got %v", err)
	}

	// Logout deletes the session.
	if _, err := db.Exec("UPDATE session SET created_at = ?, last_seen_at = ?, expires_at = ? WHERE token_hash = ?", now.UnixMilli(), now.UnixMilli(), futureMs, storedHash); err != nil {
		t.Fatalf("restore session: %v", err)
	}
	if err := svc.Logout(token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.ValidateSession(token); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("expected ErrUnauthorized after logout, got %v", err)
	}
}

func TestAccountLockoutAndSuccessClearsCounters(t *testing.T) {
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	svc, _ := newTestAuthService(t, func() time.Time { return now })

	pw := "red barn on maple road"
	email := "alice@example.invalid"
	if _, err := svc.CreateUser(email, "Alice", pw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// 4 wrong attempts from distinct IPs should not lock yet.
	for i := 0; i < 4; i++ {
		_, _, _, err := svc.Login(fmt.Sprintf("198.51.100.%d", i+1), email, "wrong password phrase")
		if !errors.Is(err, services.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: expected ErrInvalidCredentials, got %v", i+1, err)
		}
	}

	// Successful login clears the account's failure counters.
	if _, _, _, err := svc.Login("198.51.100.50", email, pw); err != nil {
		t.Fatalf("expected successful login after 4 failures, got %v", err)
	}

	// 4 more failures after success should still not lock.
	for i := 0; i < 4; i++ {
		_, _, _, err := svc.Login(fmt.Sprintf("198.51.100.%d", i+60), email, "wrong password phrase")
		if !errors.Is(err, services.ErrInvalidCredentials) {
			t.Fatalf("post-reset attempt %d: expected ErrInvalidCredentials, got %v", i+1, err)
		}
	}

	// 5th failure triggers the 15-min account lock on the next attempt.
	_, _, _, err := svc.Login("198.51.100.70", email, "wrong password phrase")
	if !errors.Is(err, services.ErrInvalidCredentials) {
		t.Fatalf("5th attempt should return ErrInvalidCredentials, got %v", err)
	}
	_, _, _, err = svc.Login("198.51.100.71", email, pw)
	var lockErr *services.LockError
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" {
		t.Fatalf("expected locked_account LockError, got %v", err)
	}
	if lockErr.RetryAfterSeconds <= 0 {
		t.Fatalf("expected positive RetryAfterSeconds, got %d", lockErr.RetryAfterSeconds)
	}

	// After 15 minutes + 1s, lock clears and login works again.
	now = now.Add(15*time.Minute + time.Second)
	if _, _, _, err := svc.Login("198.51.100.72", email, pw); err != nil {
		t.Fatalf("expected login after 15m lock expiry, got %v", err)
	}
}

func TestAccountLongLockout20In24Hours(t *testing.T) {
	now := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	svc, _ := newTestAuthService(t, func() time.Time { return now })

	email := "longlock@example.invalid"
	pw := "green tractor by the creek"
	if _, err := svc.CreateUser(email, "Long", pw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// 4 waves of 5 failures spaced 20 minutes apart = 20 failures in < 2 hours.
	for wave := 0; wave < 4; wave++ {
		for i := 0; i < 5; i++ {
			ip := fmt.Sprintf("203.0.113.%d", wave*10+i+1)
			_, _, _, err := svc.Login(ip, email, "incorrect password")
			if !errors.Is(err, services.ErrInvalidCredentials) {
				t.Fatalf("wave %d attempt %d: expected ErrInvalidCredentials, got %v", wave, i, err)
			}
		}
		if wave < 3 {
			// Advance past 15-min short lock window.
			now = now.Add(20 * time.Minute)
		}
	}

	// Advance 20 minutes past short lock; 24-hour lock must still hold!
	now = now.Add(20 * time.Minute)
	_, _, _, err := svc.Login("203.0.113.200", email, pw)
	var lockErr *services.LockError
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" {
		t.Fatalf("expected 24h locked_account after 20 failures, got %v", err)
	}
	if lockErr.RetryAfterSeconds < 23*3600 {
		t.Fatalf("expected ~24h RetryAfterSeconds, got %d", lockErr.RetryAfterSeconds)
	}
}

func TestUnknownEmailLockoutParity(t *testing.T) {
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	svc, _ := newTestAuthService(t, func() time.Time { return now })

	unknown := "DoesNotExist@Example.INVALID"
	for i := 0; i < 5; i++ {
		_, _, _, err := svc.Login(fmt.Sprintf("198.51.100.%d", i+1), unknown, "some wrong password")
		if !errors.Is(err, services.ErrInvalidCredentials) {
			t.Fatalf("unknown email attempt %d: expected ErrInvalidCredentials, got %v", i+1, err)
		}
	}

	// 6th attempt (with different casing) must hit locked_account identically to a real account.
	_, _, _, err := svc.Login("198.51.100.99", "doesnotexist@example.invalid", "some wrong password")
	var lockErr *services.LockError
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" {
		t.Fatalf("expected locked_account for unknown email, got %v", err)
	}
}

func TestIPBlockAcrossDifferentAccounts(t *testing.T) {
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	svc, _ := newTestAuthService(t, func() time.Time { return now })

	pw := "blue river under autumn sky"
	if _, err := svc.CreateUser("real@example.invalid", "Real", pw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	attackerIP := "203.0.113.77"
	// 10 failures across 10 different accounts from the same IP.
	for i := 0; i < 10; i++ {
		_, _, _, err := svc.Login(attackerIP, fmt.Sprintf("user%d@example.invalid", i), "wrong password")
		if !errors.Is(err, services.ErrInvalidCredentials) {
			t.Fatalf("ip attempt %d: expected ErrInvalidCredentials, got %v", i+1, err)
		}
	}

	// Next attempt from that IP is blocked even for a valid account with valid password.
	_, _, _, err := svc.Login(attackerIP, "real@example.invalid", pw)
	var lockErr *services.LockError
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_ip" {
		t.Fatalf("expected locked_ip, got %v", err)
	}

	// Another IP can still sign in to real@example.invalid.
	if _, _, _, err := svc.Login("203.0.113.88", "real@example.invalid", pw); err != nil {
		t.Fatalf("expected different IP to succeed, got %v", err)
	}
}

func TestLockoutLastsFullRetryAfterDuration(t *testing.T) {
	t.Run("account short rule", func(t *testing.T) {
		base := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
		now := base
		svc, _ := newTestAuthService(t, func() time.Time { return now })

		email := "short-retry@example.invalid"
		pw := "red barn on maple road"
		if _, err := svc.CreateUser(email, "Short", pw); err != nil {
			t.Fatalf("CreateUser: %v", err)
		}

		// Failures at t=0, 1, 2, 3, 14 min span 14 min (<= 15 min window),
		// promising a 15-min lock until t=29 min.
		offsets := []time.Duration{0, 1 * time.Minute, 2 * time.Minute, 3 * time.Minute, 14 * time.Minute}
		for i, off := range offsets {
			now = base.Add(off)
			_, _, _, err := svc.Login(fmt.Sprintf("198.51.100.%d", i+1), email, "wrong password phrase")
			if !errors.Is(err, services.ErrInvalidCredentials) {
				t.Fatalf("failure %d at +%v: expected ErrInvalidCredentials, got %v", i+1, off, err)
			}
		}

		// At t=14m: locked for 15m (900s).
		now = base.Add(14 * time.Minute)
		lock, err := svc.CheckLock("198.51.100.99", email)
		if err != nil || lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds != 900 {
			t.Fatalf("at t=14m: got lock=%+v err=%v, want locked_account 900s", lock, err)
		}

		// At t=15m: t=0 has left the 15-min window, but the lock must still hold (840s left).
		now = base.Add(15 * time.Minute)
		lock, err = svc.CheckLock("198.51.100.99", email)
		if err != nil || lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds != 840 {
			t.Fatalf("at t=15m: got lock=%+v err=%v, want locked_account 840s", lock, err)
		}

		// At t=28m59s: still locked with 1s remaining.
		now = base.Add(28*time.Minute + 59*time.Second)
		lock, err = svc.CheckLock("198.51.100.99", email)
		if err != nil || lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds != 1 {
			t.Fatalf("at t=28m59s: got lock=%+v err=%v, want locked_account 1s", lock, err)
		}

		// At t=29m: lock ends and login succeeds.
		now = base.Add(29 * time.Minute)
		if _, _, _, err := svc.Login("198.51.100.99", email, pw); err != nil {
			t.Fatalf("at t=29m: expected login to succeed, got %v", err)
		}
	})

	t.Run("non-qualifying spread does not lock", func(t *testing.T) {
		base := time.Date(2026, 3, 10, 13, 0, 0, 0, time.UTC)
		now := base
		svc, _ := newTestAuthService(t, func() time.Time { return now })

		email := "spread@example.invalid"
		// 5 failures spanning 16 min (> 15 min window) must not trigger a lock.
		offsets := []time.Duration{0, 1 * time.Minute, 2 * time.Minute, 3 * time.Minute, 16 * time.Minute}
		for i, off := range offsets {
			now = base.Add(off)
			_, _, _, err := svc.Login(fmt.Sprintf("198.51.100.%d", i+1), email, "wrong password phrase")
			if !errors.Is(err, services.ErrInvalidCredentials) {
				t.Fatalf("failure %d at +%v: expected ErrInvalidCredentials, got %v", i+1, off, err)
			}
		}
		lock, err := svc.CheckLock("198.51.100.99", email)
		if err != nil || lock != nil {
			t.Fatalf("expected no lock for 16m spread, got lock=%+v err=%v", lock, err)
		}
	})

	t.Run("ip rule", func(t *testing.T) {
		base := time.Date(2026, 3, 10, 14, 0, 0, 0, time.UTC)
		now := base
		svc, _ := newTestAuthService(t, func() time.Time { return now })

		ip := "203.0.113.55"
		// 9 failures at t=0..8m and 10th at t=14m -> IP locked until t=29m.
		for i := 0; i < 10; i++ {
			off := time.Duration(i) * time.Minute
			if i == 9 {
				off = 14 * time.Minute
			}
			now = base.Add(off)
			_, _, _, err := svc.Login(ip, fmt.Sprintf("acct%d@example.invalid", i), "wrong password")
			if !errors.Is(err, services.ErrInvalidCredentials) {
				t.Fatalf("ip failure %d: expected ErrInvalidCredentials, got %v", i+1, err)
			}
		}

		// At t=15m (after t=0 leaves the 15-min window): still locked until t=29m.
		now = base.Add(15 * time.Minute)
		lock, err := svc.CheckLock(ip, "fresh@example.invalid")
		if err != nil || lock == nil || lock.Reason != "locked_ip" || lock.RetryAfterSeconds != 840 {
			t.Fatalf("ip at t=15m: got lock=%+v err=%v, want locked_ip 840s", lock, err)
		}

		// At t=28m59s: still locked (1s left).
		now = base.Add(28*time.Minute + 59*time.Second)
		lock, err = svc.CheckLock(ip, "fresh@example.invalid")
		if err != nil || lock == nil || lock.Reason != "locked_ip" || lock.RetryAfterSeconds != 1 {
			t.Fatalf("ip at t=28m59s: got lock=%+v err=%v, want locked_ip 1s", lock, err)
		}

		// At t=29m: unlocked.
		now = base.Add(29 * time.Minute)
		lock, err = svc.CheckLock(ip, "fresh@example.invalid")
		if err != nil || lock != nil {
			t.Fatalf("ip at t=29m: expected unlocked, got lock=%+v err=%v", lock, err)
		}
	})

	t.Run("account long rule", func(t *testing.T) {
		base := time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC)
		now := base
		svc, _ := newTestAuthService(t, func() time.Time { return now })

		email := "long-retry@example.invalid"
		pw := "green tractor by the creek"
		if _, err := svc.CreateUser(email, "LongRetry", pw); err != nil {
			t.Fatalf("CreateUser: %v", err)
		}

		// 3 waves at t=0, 20m, 40m and 4th wave at t=23h -> 20 failures spanning 23h (<= 24h),
		// promising a 24-hour lock until t=47h.
		waveOffsets := []time.Duration{0, 20 * time.Minute, 40 * time.Minute, 23 * time.Hour}
		for w, off := range waveOffsets {
			now = base.Add(off)
			for i := 0; i < 5; i++ {
				ip := fmt.Sprintf("203.0.113.%d", w*10+i+1)
				_, _, _, err := svc.Login(ip, email, "wrong password phrase")
				if !errors.Is(err, services.ErrInvalidCredentials) {
					t.Fatalf("wave %d attempt %d: expected ErrInvalidCredentials, got %v", w, i, err)
				}
			}
		}

		// At t=24h01m: wave 0 at t=0 has left the 24h window and short lock ended,
		// but the 24h lock must still hold until t=47h (22h59m left).
		now = base.Add(24*time.Hour + time.Minute)
		lock, err := svc.CheckLock("203.0.113.200", email)
		wantSecs := int((22*time.Hour + 59*time.Minute) / time.Second)
		if err != nil || lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds != wantSecs {
			t.Fatalf("at t=24h01m: got lock=%+v err=%v, want locked_account %ds", lock, err, wantSecs)
		}

		// At t=46h59m59s: still locked (1s left).
		now = base.Add(46*time.Hour + 59*time.Minute + 59*time.Second)
		lock, err = svc.CheckLock("203.0.113.200", email)
		if err != nil || lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds != 1 {
			t.Fatalf("at t=46h59m59s: got lock=%+v err=%v, want locked_account 1s", lock, err)
		}

		// At t=47h: unlocked, and a successful login clears prior counters.
		now = base.Add(47 * time.Hour)
		if _, _, _, err := svc.Login("203.0.113.200", email, pw); err != nil {
			t.Fatalf("at t=47h: expected login to succeed, got %v", err)
		}
		// One failure after success must not re-trigger the 24h lock.
		if _, _, _, err := svc.Login("203.0.113.201", email, "wrong password phrase"); !errors.Is(err, services.ErrInvalidCredentials) {
			t.Fatalf("post-success failure: expected ErrInvalidCredentials, got %v", err)
		}
		if lock, err := svc.CheckLock("203.0.113.202", email); err != nil || lock != nil {
			t.Fatalf("after success + 1 failure: expected unlocked, got lock=%+v err=%v", lock, err)
		}
	})
}

func TestRateLimitWindowNotExtendedByFlood(t *testing.T) {
	now := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	svc, _ := newTestAuthService(t, func() time.Time { return now })

	for i := 0; i < services.RateLimitMax; i++ {
		if !svc.AllowRequest("198.51.100.5") {
			t.Fatalf("expected request %d to be allowed", i+1)
		}
	}
	now = now.Add(time.Millisecond)
	for i := 0; i < 100; i++ {
		if svc.AllowRequest("198.51.100.5") {
			t.Fatalf("expected flood request %d to be rejected", i+1)
		}
	}
	now = now.Add(services.RateLimitWindow)
	if !svc.AllowRequest("198.51.100.5") {
		t.Fatal("rejected flood must not extend the rate limit window")
	}
}

func TestDefaultFailureDelayEnforced(t *testing.T) {
	db := openTestAuthDB(t)
	svc := services.NewAuthService(&repos.AuthRepo{DB: db})

	start := time.Now()
	_, _, _, err := svc.Login("203.0.113.9", "nobody@example.invalid", "some wrong password")
	elapsed := time.Since(start)
	if !errors.Is(err, services.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
	if elapsed < 500*time.Millisecond {
		t.Fatalf("expected failure delay >= 500ms, got %v", elapsed)
	}
}

func TestChangePasswordServiceRulesAndSessionRotation(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := newTestAuthService(t, func() time.Time { return now })

	email := "alice@example.invalid"
	oldPw := "red barn on maple road"
	newPw := "green tractor by the creek"

	user, err := svc.CreateUser(email, "Alice", oldPw)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	_, tok1, _, err := svc.Login("198.51.100.1", email, oldPw)
	if err != nil {
		t.Fatalf("Login session 1: %v", err)
	}
	_, tok2, _, err := svc.Login("198.51.100.2", email, oldPw)
	if err != nil {
		t.Fatalf("Login session 2: %v", err)
	}

	// Same as current password -> ErrPasswordUnchanged.
	if _, _, err := svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, oldPw); !errors.Is(err, services.ErrPasswordUnchanged) {
		t.Fatalf("expected ErrPasswordUnchanged, got %v", err)
	}

	// Policy violations (too short, derived from email/name, full email, common) -> PasswordPolicyError.
	for _, badNext := range []string{
		"short",
		"alice123456",
		"alice@example.invalid",
		"alice@example.invalid2026!",
		"password123",
	} {
		_, _, err := svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, badNext)
		var policyErr *services.PasswordPolicyError
		if !errors.As(err, &policyErr) {
			t.Fatalf("expected PasswordPolicyError for %q, got %v", badNext, err)
		}
		first, _ := utf8.DecodeRuneInString(policyErr.Message)
		if !unicode.IsUpper(first) || !strings.HasSuffix(policyErr.Message, ".") {
			t.Fatalf("expected sentence-case policy message ending with period for %q, got %q", badNext, policyErr.Message)
		}
	}

	// Success rotates session, revokes other sessions, and updates password hash.
	rotatedToken, maxAge, err := svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, newPw)
	if err != nil {
		t.Fatalf("ChangePassword success: %v", err)
	}
	if rotatedToken == "" || rotatedToken == tok1 || rotatedToken == tok2 {
		t.Fatal("expected a fresh rotated session token")
	}
	if maxAge != services.SessionAbsoluteDuration {
		t.Fatalf("expected maxAge %v, got %v", services.SessionAbsoluteDuration, maxAge)
	}

	if _, err := svc.ValidateSession(tok1); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("expected old requesting session to be invalid, got %v", err)
	}
	if _, err := svc.ValidateSession(tok2); !errors.Is(err, services.ErrUnauthorized) {
		t.Fatalf("expected second session to be invalid, got %v", err)
	}
	if got, err := svc.ValidateSession(rotatedToken); err != nil || got.ID != user.ID {
		t.Fatalf("expected rotated session to be valid, user=%v err=%v", got, err)
	}

	// Old password no longer works; new password works.
	if _, _, _, err := svc.Login("198.51.100.3", email, oldPw); !errors.Is(err, services.ErrInvalidCredentials) {
		t.Fatalf("expected old password login to fail, got %v", err)
	}
	if _, _, _, err := svc.Login("198.51.100.3", email, newPw); err != nil {
		t.Fatalf("expected new password login to succeed, got %v", err)
	}
}

func TestChangePasswordWrongCurrentFailureDelayAndLockout(t *testing.T) {
	now := time.Date(2026, 5, 2, 12, 0, 0, 0, time.UTC)
	svc, _ := newTestAuthService(t, func() time.Time { return now })

	delayCalls := 0
	svc.FailureDelay = func() { delayCalls++ }

	email := "bob@example.invalid"
	pw := "blue river under autumn sky"
	user, err := svc.CreateUser(email, "Bob", pw)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	_, tok, _, err := svc.Login("198.51.100.10", email, pw)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	// 5 wrong current password attempts increment the account failure counter and apply delay.
	for i := 0; i < 5; i++ {
		ip := fmt.Sprintf("198.51.100.%d", 20+i)
		_, _, err := svc.ChangePassword(ip, user.ID, tok, "wrong current password", "silver cedar along quiet hill")
		if !errors.Is(err, services.ErrWrongCurrentPassword) {
			t.Fatalf("attempt %d: expected ErrWrongCurrentPassword, got %v", i+1, err)
		}
	}
	if delayCalls != 5 {
		t.Fatalf("expected 5 failureDelay calls, got %d", delayCalls)
	}

	// 6th attempt is locked with locked_account (even with the right current password).
	_, _, err = svc.ChangePassword("198.51.100.99", user.ID, tok, pw, "silver cedar along quiet hill")
	var lockErr *services.LockError
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" {
		t.Fatalf("expected locked_account LockError, got %v", err)
	}
	if delayCalls != 6 {
		t.Fatalf("expected failureDelay on locked attempt too, got %d", delayCalls)
	}

	// Login is also locked for the same account.
	_, _, _, err = svc.Login("198.51.100.100", email, pw)
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" {
		t.Fatalf("expected Login to share locked_account lockout, got %v", err)
	}
}

func TestChangePasswordEmptyCurrentCountsTowardLockout(t *testing.T) {
	now := time.Date(2026, 5, 3, 12, 0, 0, 0, time.UTC)
	svc, _ := newTestAuthService(t, func() time.Time { return now })

	delayCalls := 0
	svc.FailureDelay = func() { delayCalls++ }

	email := "emptycur@example.invalid"
	pw := "blue river under autumn sky"
	user, err := svc.CreateUser(email, "EmptyCur", pw)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	_, tok, _, err := svc.Login("198.51.100.10", email, pw)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	// 5 empty current password attempts must count as failures and apply failure delay.
	for i := 0; i < 5; i++ {
		ip := fmt.Sprintf("198.51.100.%d", 20+i)
		_, _, err := svc.ChangePassword(ip, user.ID, tok, "", "silver cedar along quiet hill")
		if !errors.Is(err, services.ErrWrongCurrentPassword) {
			t.Fatalf("empty attempt %d: expected ErrWrongCurrentPassword, got %v", i+1, err)
		}
	}
	if delayCalls != 5 {
		t.Fatalf("expected 5 failureDelay calls for empty current password, got %d", delayCalls)
	}

	// 6th attempt hits locked_account even with the valid current password.
	_, _, err = svc.ChangePassword("198.51.100.99", user.ID, tok, pw, "silver cedar along quiet hill")
	var lockErr *services.LockError
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" {
		t.Fatalf("expected locked_account LockError after 5 empty current passwords, got %v", err)
	}
	if delayCalls != 6 {
		t.Fatalf("expected failureDelay on locked attempt, got %d", delayCalls)
	}
}

// When the IP and account are both locked, Retry-After must report the lock
// that ends later; otherwise a client retrying at the promised time is still
// refused.
func TestCheckLockReportsLongerOfIPAndAccountLocks(t *testing.T) {
	now := time.Date(2026, 3, 11, 12, 0, 0, 0, time.UTC)
	svc, db := newTestAuthService(t, func() time.Time { return now })

	const ip, account = "198.51.100.7", "both-locked@example.invalid"
	// 20 failures from one IP within the last 10 minutes trip the IP rule
	// (10/15m → 15m) and the long account rule (20/24h → 24h).
	for i := 0; i < 20; i++ {
		at := now.Add(-10*time.Minute + time.Duration(i)*30*time.Second).UnixMilli()
		if _, err := db.Exec(
			`INSERT INTO login_attempt (at, ip, account, success, reason) VALUES (?, ?, ?, 0, 'bad_credentials')`,
			at, ip, account,
		); err != nil {
			t.Fatalf("insert attempt: %v", err)
		}
	}

	lock, err := svc.CheckLock(ip, account)
	if err != nil || lock == nil {
		t.Fatalf("CheckLock: lock=%+v err=%v, want a lock", lock, err)
	}
	if lock.Reason != "locked_account" {
		t.Fatalf("reason = %q, want locked_account (the 24h lock outlasts the 15m IP block)", lock.Reason)
	}
	if lock.RetryAfterSeconds < int((23 * time.Hour).Seconds()) {
		t.Fatalf("RetryAfterSeconds = %d, want ~24h", lock.RetryAfterSeconds)
	}
}
