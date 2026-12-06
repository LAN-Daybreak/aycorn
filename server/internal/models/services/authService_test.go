package services

import (
	"cmp"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func wantErr(t *testing.T, got, target error) {
	t.Helper()
	if !errors.Is(got, target) {
		t.Fatalf("got error %v, want %v", got, target)
	}
}

func errOf[T any](_ T, err error) error { return err }

func TestPasswordHashingAndPolicy(t *testing.T) {
	pw := "red barn on maple road"
	h1, err := HashPassword(pw)
	testdb.NoErr(t, err)
	h2, err := HashPassword(pw)
	testdb.NoErr(t, err)
	if !strings.HasPrefix(h1, "scrypt$") || len(strings.Split(h1, "$")) != 3 || h1 == h2 {
		t.Fatalf("bad hash or reused salt: h1=%q h2=%q", h1, h2)
	}
	if !VerifyPassword(pw, h1) || VerifyPassword("wrong", h1) || VerifyPassword(pw, "bad") || VerifyPassword(pw, "scrypt$abc$def") {
		t.Fatal("VerifyPassword mismatch")
	}

	const defEmail, defName = "alice@example.invalid", "Alice"
	for _, tc := range []struct {
		name, pw, email, user string
		wantErr               bool
	}{
		{"valid passphrase", pw, "", "", false},
		{"long phrase w/ name", "alice walked to the green creek at dusk", "", "", false},
		{"too short", "short9chr", "", "", true},
		{"too long", strings.Repeat("a", 201), "", "", true},
		{"common affixed", "999welcome!!!2026", "", "", true},
		{"repeated char", "aaaaaaaaaaaa", "", "", true},
		{"digit sequence", "1234567890extra", "", "", true},
		{"email close variant", "myalice99!!", "", "Someone", true},
		{"full+short-local email", "A@B.CO2026!", "a@b.co", "Someone", true},
		{"leading-digit email", "42bob@example.invalid99!", "42bob@example.invalid", "Someone", true},
		{"user name", "antonio2026!", "user@example.invalid", "Antonio", true},
		{"few distinct chars", "abababababab", "", "", true},
	} {
		err := ValidatePassword(tc.pw, cmp.Or(tc.email, defEmail), cmp.Or(tc.user, defName))
		var pe *PasswordPolicyError
		if got := errors.As(err, &pe); got != tc.wantErr || (!tc.wantErr && err != nil) {
			t.Errorf("%s: err=%v, wantErr=%v", tc.name, err, tc.wantErr)
		}
	}
}

func TestLockoutWindowMathAndRateLimit(t *testing.T) {
	base := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	descMin := func(mins ...int) []int64 {
		out := make([]int64, len(mins))
		for i, m := range mins {
			out[len(mins)-1-i] = base.Add(time.Duration(m) * time.Minute).UnixMilli()
		}
		return out
	}

	shortRun, spreadRun := descMin(0, 1, 2, 3, 14), descMin(0, 1, 2, 3, 16)
	ipRun := descMin(0, 1, 2, 3, 4, 5, 6, 7, 8, 14)

	for _, tc := range []struct {
		name      string
		times     []int64
		rule      lockRule
		nowOffset time.Duration
		wantSecs  int
	}{
		{"short holds past window", shortRun, accountShortLockRule, 16 * time.Minute, 780},
		{"short 1s left", shortRun, accountShortLockRule, 28*time.Minute + 59*time.Second, 1},
		{"short expired", shortRun, accountShortLockRule, 29 * time.Minute, 0},
		{"spread no lock", spreadRun, accountShortLockRule, 16 * time.Minute, 0},
		{"ip holds past window", ipRun, ipLockRule, 16 * time.Minute, 780},
		{"ip expired", ipRun, ipLockRule, 29 * time.Minute, 0},
	} {
		nowMs := base.Add(tc.nowOffset).UnixMilli()
		got := 0
		if until := lockedUntilFromTimes(tc.times, tc.rule, nowMs); until != 0 {
			got = retryAfterSeconds(until, nowMs)
		}
		if got != tc.wantSecs {
			t.Errorf("%s: retryAfter=%ds, want %ds", tc.name, got, tc.wantSecs)
		}
	}

	now := base
	svc := &AuthService{Now: func() time.Time { return now }}
	for i := range RateLimitMax + 25 {
		if i == RateLimitMax {
			now = base.Add(RateLimitWindow / 2)
		}
		if svc.AllowRequest("198.51.100.5") != (i < RateLimitMax) {
			t.Fatalf("AllowRequest(%d) unexpected", i)
		}
	}
	// Advance to base + RateLimitWindow (only half a window past the flood):
	// rejected flood hits must not have extended the window, so full quota returns.
	now = base.Add(RateLimitWindow)
	for i := range RateLimitMax {
		if !svc.AllowRequest("198.51.100.5") {
			t.Fatalf("full quota not restored at request %d after flood", i+1)
		}
	}
}

func testAuthService(t *testing.T, db *sql.DB) {
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	svc := NewAuthService(&repos.AuthRepo{DB: db})
	if svc.FailureDelay == nil {
		t.Fatal("NewAuthService must configure default FailureDelay")
	}
	delayCalls := 0
	svc.Now = func() time.Time { return now }
	svc.FailureDelay = func() { delayCalls++ }

	seedFailuresAt := func(ip, acct string, n int, at time.Time) {
		t.Helper()
		for range n {
			testdb.MustExec(t, db,
				`INSERT INTO login_attempt (at, ip, account, success, reason) VALUES (?, ?, ?, 0, 'bad_credentials')`,
				at.UnixMilli(), ip, acct)
		}
	}
	seedFailures := func(ip, acct string, n int) { seedFailuresAt(ip, acct, n, now) }
	wantDelay := func(n int) {
		t.Helper()
		if delayCalls != n {
			t.Fatalf("delayCalls = %d, want %d", delayCalls, n)
		}
		delayCalls = 0
	}
	assertLocked := func(err error, reason string) {
		t.Helper()
		var le *LockError
		if !errors.As(err, &le) || le.Reason != reason || le.RetryAfterSeconds <= 0 {
			t.Fatalf("got %v, want LockError(%q)", err, reason)
		}
		wantDelay(1)
	}
	loginErr := func(ip, email, pw string) error { _, _, _, err := svc.Login(ip, email, pw); return err }

	// 1. User creation, SHA-256 session storage, sliding touch, and tampered-expires_at enforcement.
	email, oldPw, newPw := "alice@example.invalid", "red barn on maple road", "green tractor by the creek"
	u, err := svc.CreateUser("Alice@Example.INVALID", "Alice", oldPw)
	testdb.NoErr(t, err)
	if u.Email != email {
		t.Fatalf("email = %q, want %q", u.Email, email)
	}
	wantErr(t, errOf(svc.CreateUser("ALICE@example.invalid", "Alice 2", newPw)), ErrDuplicateEmail)

	user, token, maxAge, err := svc.Login("203.0.113.1", email, oldPw)
	testdb.NoErr(t, err)
	if user.ID != u.ID || maxAge != SessionAbsoluteDuration {
		t.Fatalf("Login: user=%v maxAge=%v", user, maxAge)
	}
	readSess := func() (hash string, seen, exp int64) {
		t.Helper()
		testdb.NoErr(t, db.QueryRow("SELECT token_hash, last_seen_at, expires_at FROM session WHERE user_id = ?", u.ID).Scan(&hash, &seen, &exp))
		return
	}
	storedHash, initSeen, initExp := readSess()
	if storedHash == token || storedHash != HashToken(token) {
		t.Fatalf("stored hash mismatch: %q", storedHash)
	}

	now = now.Add(5 * time.Minute)
	got, err := svc.ValidateSession(token)
	testdb.NoErr(t, err)
	if _, seen, exp := readSess(); got.ID != u.ID || seen != initSeen || exp != initExp {
		t.Fatalf("unexpected touch at +5m: user=%v seen=%d exp=%d", got, seen, exp)
	}
	now = now.Add(15 * time.Minute)
	testdb.NoErr(t, errOf(svc.ValidateSession(token)))
	if _, seen, exp := readSess(); seen != now.UnixMilli() || exp != now.UnixMilli()+SessionIdleDuration.Milliseconds() {
		t.Fatalf("expected sliding touch: seen=%d exp=%d", seen, exp)
	}

	futureMs := now.Add(10 * 24 * time.Hour).UnixMilli()
	for _, off := range [][2]time.Duration{{0, -31 * 24 * time.Hour}, {-91 * 24 * time.Hour, 0}} {
		testdb.MustExec(t, db, "UPDATE session SET created_at = ?, last_seen_at = ?, expires_at = ? WHERE token_hash = ?",
			now.Add(off[0]).UnixMilli(), now.Add(off[1]).UnixMilli(), futureMs, storedHash)
		wantErr(t, errOf(svc.ValidateSession(token)), ErrUnauthorized)
	}

	// 2. Lockout: reset on success, account/IP locks, unknown-email parity, longest-lock precedence.
	seedFailures("198.51.100.1", email, 4)
	testdb.NoErr(t, loginErr("198.51.100.50", email, oldPw))
	wantErr(t, loginErr("198.51.100.51", email, "wrong password phrase"), ErrInvalidCredentials)
	wantDelay(1)
	if lock, err := svc.CheckLock("198.51.100.52", email); err != nil || lock != nil {
		t.Fatalf("expected unlocked after reset + 1 failure: %+v err=%v", lock, err)
	}

	seedFailures("198.51.100.2", email, 4)
	assertLocked(loginErr("198.51.100.53", email, oldPw), "locked_account")
	now = now.Add(15*time.Minute + time.Second)

	// IP block spans accounts; alternate IP succeeds (proving 15m unlock and giving fresh tok1).
	seedFailures("203.0.113.77", "other@example.invalid", 10)
	assertLocked(loginErr("203.0.113.77", email, oldPw), "locked_ip")
	_, tok1, _, err := svc.Login("203.0.113.88", email, oldPw)
	testdb.NoErr(t, err)

	// Unknown email: mixed-case Login writes lowercased failure, delays, and locks identically.
	seedFailures("198.51.100.3", "ghost@example.invalid", 4)
	wantErr(t, loginErr("198.51.100.98", "Ghost@Example.INVALID", "wrong"), ErrInvalidCredentials)
	wantDelay(1)
	assertLocked(loginErr("198.51.100.99", "GHOST@example.invalid", "wrong"), "locked_account")

	// Both IP (15m) and account (24h) locked -> CheckLock reports the longer 24h lock,
	// and keeps holding after the older 10 failures age past the 24h window (proving 48h SQL lookback).
	seedFailuresAt("198.51.100.8", "both@example.invalid", 10, now.Add(-23*time.Hour))
	seedFailures("198.51.100.7", "both@example.invalid", 10)
	if lock, err := svc.CheckLock("198.51.100.7", "both@example.invalid"); err != nil || lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds < int((23*time.Hour).Seconds()) {
		t.Fatalf("CheckLock both locked = (%+v, %v), want locked_account ~24h", lock, err)
	}
	now = now.Add(2 * time.Hour)
	if lock, err := svc.CheckLock("198.51.100.7", "both@example.invalid"); err != nil || lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds < int((21*time.Hour).Seconds()) {
		t.Fatalf("CheckLock after +2h lookback = (%+v, %v), want locked_account ~22h", lock, err)
	}

	// 3. ChangePassword: empty/wrong current share lockout with Login, rotation revokes all sessions.
	tok2 := "second-browser-raw-token"
	testdb.MustExec(t, db, "INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?)",
		HashToken(tok2), u.ID, now.UnixMilli(), now.UnixMilli(), now.Add(SessionIdleDuration).UnixMilli())
	cpErr := func(ip, cur, next string) error { _, _, err := svc.ChangePassword(ip, u.ID, tok1, cur, next); return err }

	seedFailures("198.51.100.10", email, 3)
	wantErr(t, cpErr("198.51.100.10", "", newPw), ErrWrongCurrentPassword)
	wantErr(t, cpErr("198.51.100.10", "wrong password", newPw), ErrWrongCurrentPassword)
	wantDelay(2)
	assertLocked(cpErr("198.51.100.11", oldPw, newPw), "locked_account")
	assertLocked(loginErr("198.51.100.12", email, oldPw), "locked_account")

	now = now.Add(15*time.Minute + time.Second)
	rotated, maxAge, err := svc.ChangePassword("198.51.100.1", u.ID, tok1, oldPw, newPw)
	testdb.NoErr(t, err)
	if rotated == "" || rotated == tok1 || rotated == tok2 || maxAge != SessionAbsoluteDuration {
		t.Fatalf("ChangePassword success: rotated=%q maxAge=%v", rotated, maxAge)
	}
	wantErr(t, errOf(svc.ValidateSession(tok1)), ErrUnauthorized)
	wantErr(t, errOf(svc.ValidateSession(tok2)), ErrUnauthorized)
	if got, err := svc.ValidateSession(rotated); err != nil || got.ID != u.ID {
		t.Fatalf("rotated session invalid: user=%v err=%v", got, err)
	}
	wantErr(t, loginErr("198.51.100.3", email, oldPw), ErrInvalidCredentials)
	wantDelay(1)
	testdb.NoErr(t, loginErr("198.51.100.3", email, newPw))
}
