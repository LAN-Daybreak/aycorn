package services

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/waseem-polus/aycorn/server/internal/models/repos"
)

func newTestAuthService(t *testing.T, nowFn func() time.Time) (*AuthService, *sql.DB) {
	t.Helper()
	db := openTestDB(t)
	svc := NewAuthService(&repos.AuthRepo{DB: db})
	if svc.FailureDelay == nil {
		t.Fatal("NewAuthService must configure a default FailureDelay")
	}
	if nowFn != nil {
		svc.Now = nowFn
	}
	svc.FailureDelay = func() {}
	return svc, db
}

func seedFailures(t *testing.T, db *sql.DB, ip, account string, times []time.Time) {
	t.Helper()
	for _, ts := range times {
		if _, err := db.Exec(
			`INSERT INTO login_attempt (at, ip, account, success, reason) VALUES (?, ?, ?, 0, 'bad_credentials')`,
			ts.UnixMilli(), ip, account,
		); err != nil {
			t.Fatalf("seed login_attempt: %v", err)
		}
	}
}

func TestPasswordHashingAndPolicy(t *testing.T) {
	pw := "red barn on maple road"
	h1, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	h2, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword second: %v", err)
	}
	if !strings.HasPrefix(h1, "scrypt$") || len(strings.Split(h1, "$")) != 3 || h1 == h2 {
		t.Fatalf("unexpected hash format or reused salt: h1=%q h2=%q", h1, h2)
	}
	if !VerifyPassword(pw, h1) {
		t.Fatal("VerifyPassword failed for matching password")
	}
	for _, bad := range []struct{ pw, hash string }{
		{"wrong password phrase", h1},
		{pw, "not-a-valid-hash"},
		{pw, "scrypt$abc$def"},
	} {
		if VerifyPassword(bad.pw, bad.hash) {
			t.Fatalf("VerifyPassword unexpectedly accepted (%q, %q)", bad.pw, bad.hash)
		}
	}

	cases := []struct {
		name     string
		password string
		email    string
		userName string
		wantErr  bool
	}{
		{"valid passphrase", pw, "alice@example.invalid", "Alice", false},
		{"long phrase containing name", "alice walked to the green creek at dusk", "alice@example.invalid", "Alice", false},
		{"too short", "short9chr", "alice@example.invalid", "Alice", true},
		{"too long", strings.Repeat("a", 201), "alice@example.invalid", "Alice", true},
		{"common exact", "password123", "alice@example.invalid", "Alice", true},
		{"common with trailing affixes", "password!!!2026", "alice@example.invalid", "Alice", true},
		{"common with leading digits", "999welcome123", "alice@example.invalid", "Alice", true},
		{"repeated char", "aaaaaaaaaaaa", "alice@example.invalid", "Alice", true},
		{"digit sequence", "1234567890extra", "alice@example.invalid", "Alice", true},
		{"alpha sequence", "abcdefghij99", "alice@example.invalid", "Alice", true},
		{"email local digits", "alice123456", "alice@example.invalid", "Someone", true},
		{"email local close variant", "myalice99!!", "alice@example.invalid", "Someone", true},
		{"full email exact", "alice@example.invalid", "alice@example.invalid", "Someone", true},
		{"full email mixed case", "Alice@Example.Invalid", "alice@example.invalid", "Someone", true},
		{"full email with suffix", "Alice@Example.Invalid2026!", "alice@example.invalid", "Someone", true},
		{"email with leading digits", "42bob@example.invalid99!", "42bob@example.invalid", "Someone", true},
		{"short local full email", "a@b.co123456", "a@b.co", "Someone", true},
		{"user name", "antonio2026!", "user@example.invalid", "Antonio", true},
		{"too few distinct chars", "abababababab", "alice@example.invalid", "Alice", true},
	}
	for _, tc := range cases {
		err := ValidatePassword(tc.password, tc.email, tc.userName)
		if !tc.wantErr {
			if err != nil {
				t.Errorf("%s: unexpected error %v", tc.name, err)
			}
			continue
		}
		var policyErr *PasswordPolicyError
		if !errors.As(err, &policyErr) {
			t.Errorf("%s: got %T (%v), want *PasswordPolicyError", tc.name, err, err)
			continue
		}
		first, _ := utf8.DecodeRuneInString(policyErr.Message)
		if !unicode.IsUpper(first) || !strings.HasSuffix(policyErr.Message, ".") {
			t.Errorf("%s: expected sentence-case message ending with period, got %q", tc.name, policyErr.Message)
		}
	}
}

func TestLockoutWindowMathAndRateLimit(t *testing.T) {
	base := time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)
	descMs := func(offsets ...time.Duration) []int64 {
		out := make([]int64, len(offsets))
		for i, off := range offsets {
			out[len(offsets)-1-i] = base.Add(off).UnixMilli()
		}
		return out
	}

	shortRun := descMs(0, time.Minute, 2*time.Minute, 3*time.Minute, 14*time.Minute)
	spreadRun := descMs(0, time.Minute, 2*time.Minute, 3*time.Minute, 16*time.Minute)
	ipRun := descMs(0, time.Minute, 2*time.Minute, 3*time.Minute, 4*time.Minute, 5*time.Minute, 6*time.Minute, 7*time.Minute, 8*time.Minute, 14*time.Minute)
	var longOffsets []time.Duration
	for _, w := range []time.Duration{0, 20 * time.Minute, 40 * time.Minute, 23 * time.Hour} {
		for i := 0; i < 5; i++ {
			longOffsets = append(longOffsets, w)
		}
	}
	longRun := descMs(longOffsets...)

	cases := []struct {
		name      string
		times     []int64
		rule      lockRule
		nowOffset time.Duration
		wantSecs  int // 0 means unlocked
	}{
		{"short lock at trigger", shortRun, accountShortLockRule, 14 * time.Minute, 900},
		{"short lock holds after oldest leaves window", shortRun, accountShortLockRule, 15 * time.Minute, 840},
		{"short lock 1s left", shortRun, accountShortLockRule, 28*time.Minute + 59*time.Second, 1},
		{"short lock expired", shortRun, accountShortLockRule, 29 * time.Minute, 0},
		{"non-qualifying spread does not lock", spreadRun, accountShortLockRule, 16 * time.Minute, 0},
		{"ip lock holds after oldest leaves window", ipRun, ipLockRule, 15 * time.Minute, 840},
		{"ip lock expired", ipRun, ipLockRule, 29 * time.Minute, 0},
		{"long lock holds after wave 0 leaves 24h window", longRun, accountLongLockRule, 24*time.Hour + time.Minute, int((22*time.Hour + 59*time.Minute) / time.Second)},
		{"long lock 1s left", longRun, accountLongLockRule, 46*time.Hour + 59*time.Minute + 59*time.Second, 1},
		{"long lock expired", longRun, accountLongLockRule, 47 * time.Hour, 0},
	}
	for _, tc := range cases {
		nowMs := base.Add(tc.nowOffset).UnixMilli()
		until := lockedUntilFromTimes(tc.times, tc.rule, nowMs)
		if tc.wantSecs == 0 {
			if until != 0 {
				t.Errorf("%s: got until=%d, want unlocked", tc.name, until)
			}
			continue
		}
		if until == 0 {
			t.Errorf("%s: expected lock (%ds), got unlocked", tc.name, tc.wantSecs)
			continue
		}
		if got := retryAfterSeconds(until, nowMs); got != tc.wantSecs {
			t.Errorf("%s: RetryAfterSeconds=%d, want %d", tc.name, got, tc.wantSecs)
		}
	}

	// Pure in-memory rate limiter (no DB or scrypt required).
	now := base
	svc := &AuthService{Now: func() time.Time { return now }}
	for i := 0; i < RateLimitMax; i++ {
		if !svc.AllowRequest("198.51.100.5") {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}
	now = now.Add(time.Millisecond)
	for i := 0; i < 50; i++ {
		if svc.AllowRequest("198.51.100.5") {
			t.Fatalf("flood request %d should be rejected", i+1)
		}
	}
	now = now.Add(RateLimitWindow)
	if !svc.AllowRequest("198.51.100.5") {
		t.Fatal("rejected flood must not extend the rate limit window")
	}
}

func TestUserAndSessionLifecycle(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	svc, db := newTestAuthService(t, func() time.Time { return now })

	pw := "red barn on maple road"
	u, err := svc.CreateUser("Alice@Example.INVALID", "Alice", pw)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if u.Email != "alice@example.invalid" {
		t.Fatalf("email = %q, want lowercase", u.Email)
	}
	if _, err := svc.CreateUser("ALICE@example.invalid", "Alice Two", "green tractor by the creek"); !errors.Is(err, ErrDuplicateEmail) {
		t.Fatalf("duplicate email: got %v, want ErrDuplicateEmail", err)
	}

	user, token, maxAge, err := svc.Login("203.0.113.1", "alice@example.invalid", pw)
	if err != nil || user.ID != u.ID || maxAge != SessionAbsoluteDuration {
		t.Fatalf("Login: user=%v maxAge=%v err=%v", user, maxAge, err)
	}

	// Only SHA-256 hash is stored, never the raw token.
	var storedHash string
	var initialLastSeen, initialExpires int64
	if err := db.QueryRow("SELECT token_hash, last_seen_at, expires_at FROM session WHERE user_id = ?", u.ID).
		Scan(&storedHash, &initialLastSeen, &initialExpires); err != nil {
		t.Fatalf("query session: %v", err)
	}
	if storedHash == token || storedHash != HashToken(token) {
		t.Fatalf("stored hash mismatch: got %q, want %q", storedHash, HashToken(token))
	}

	// Immediate validate does not touch; validate after 15m slides timestamps.
	if got, err := svc.ValidateSession(token); err != nil || got.ID != u.ID {
		t.Fatalf("immediate validate: user=%v err=%v", got, err)
	}
	var lastSeen, expires int64
	if err := db.QueryRow("SELECT last_seen_at, expires_at FROM session WHERE token_hash = ?", storedHash).Scan(&lastSeen, &expires); err != nil {
		t.Fatalf("query session after immediate validate: %v", err)
	}
	if lastSeen != initialLastSeen || expires != initialExpires {
		t.Fatalf("unexpected touch within 10m: last_seen=%d expires=%d", lastSeen, expires)
	}

	now = now.Add(15 * time.Minute)
	if _, err := svc.ValidateSession(token); err != nil {
		t.Fatalf("validate after 15m: %v", err)
	}
	if err := db.QueryRow("SELECT last_seen_at, expires_at FROM session WHERE token_hash = ?", storedHash).Scan(&lastSeen, &expires); err != nil {
		t.Fatalf("query session after touch: %v", err)
	}
	if lastSeen != now.UnixMilli() || expires != now.UnixMilli()+SessionIdleDuration.Milliseconds() {
		t.Fatalf("expected sliding touch: got last_seen=%d expires=%d", lastSeen, expires)
	}

	// Idle (31d) and absolute (91d) expiries enforced even if expires_at is tampered into the future.
	futureMs := now.Add(10 * 24 * time.Hour).UnixMilli()
	if _, err := db.Exec("UPDATE session SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?", now.Add(-31*24*time.Hour).UnixMilli(), futureMs, storedHash); err != nil {
		t.Fatalf("set idle session: %v", err)
	}
	if _, err := svc.ValidateSession(token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("idle session: got %v, want ErrUnauthorized", err)
	}
	if _, err := db.Exec("UPDATE session SET created_at = ?, last_seen_at = ?, expires_at = ? WHERE token_hash = ?", now.Add(-91*24*time.Hour).UnixMilli(), now.UnixMilli(), futureMs, storedHash); err != nil {
		t.Fatalf("set expired session: %v", err)
	}
	if _, err := svc.ValidateSession(token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("absolute-expired session: got %v, want ErrUnauthorized", err)
	}

	// Restore valid timestamps, confirm active, then verify Logout invalidates it.
	if _, err := db.Exec("UPDATE session SET created_at = ?, last_seen_at = ?, expires_at = ? WHERE token_hash = ?", now.UnixMilli(), now.UnixMilli(), futureMs, storedHash); err != nil {
		t.Fatalf("restore session: %v", err)
	}
	if _, err := svc.ValidateSession(token); err != nil {
		t.Fatalf("restored session should be valid before logout: %v", err)
	}
	if err := svc.Logout(token); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.ValidateSession(token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("post-logout validate: got %v, want ErrUnauthorized", err)
	}
}

func TestLockoutIntegration(t *testing.T) {
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	svc, db := newTestAuthService(t, func() time.Time { return now })

	delayCalls := 0
	svc.FailureDelay = func() { delayCalls++ }

	email := "alice@example.invalid"
	pw := "red barn on maple road"
	if _, err := svc.CreateUser(email, "Alice", pw); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// 4 prior failures -> successful login clears counters -> 1 new failure invokes FailureDelay and does not lock.
	seedFailures(t, db, "198.51.100.1", email, []time.Time{now, now, now, now})
	if _, _, _, err := svc.Login("198.51.100.50", email, pw); err != nil {
		t.Fatalf("login after 4 failures: %v", err)
	}
	if _, _, _, err := svc.Login("198.51.100.51", email, "wrong password phrase"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("1st failure after reset: got %v, want ErrInvalidCredentials", err)
	}
	if delayCalls != 1 {
		t.Fatalf("expected failureDelay on wrong-password login, got %d", delayCalls)
	}
	if lock, err := svc.CheckLock("198.51.100.52", email); err != nil || lock != nil {
		t.Fatalf("expected unlocked after reset + 1 failure, got lock=%+v err=%v", lock, err)
	}

	// 4 more failures (5 total since success) -> next attempt locked_account + failureDelay -> unlocks after 15m+1s.
	seedFailures(t, db, "198.51.100.2", email, []time.Time{now, now, now, now})
	prevDelays := delayCalls
	_, _, _, err := svc.Login("198.51.100.53", email, pw)
	var lockErr *LockError
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" || lockErr.RetryAfterSeconds <= 0 {
		t.Fatalf("expected locked_account LockError, got %v", err)
	}
	if delayCalls != prevDelays+1 {
		t.Fatalf("expected failureDelay on locked login, calls=%d want %d", delayCalls, prevDelays+1)
	}
	now = now.Add(15*time.Minute + time.Second)
	if _, _, _, err := svc.Login("198.51.100.54", email, pw); err != nil {
		t.Fatalf("login after 15m lock expiry: %v", err)
	}

	// Unknown email parity: a real mixed-case Login records a lowercased bad_credentials
	// row, applies FailureDelay, and tips the account into locked_account identically to a real user.
	seedFailures(t, db, "198.51.100.3", "doesnotexist@example.invalid", []time.Time{now, now, now, now})
	prevDelays = delayCalls
	if _, _, _, err := svc.Login("198.51.100.98", "DoesNotExist@Example.INVALID", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown email 5th failure: got %v, want ErrInvalidCredentials", err)
	}
	if delayCalls != prevDelays+1 {
		t.Fatalf("expected failureDelay on unknown-email login, calls=%d want %d", delayCalls, prevDelays+1)
	}
	_, _, _, err = svc.Login("198.51.100.99", "DOESNOTEXIST@example.invalid", "wrong")
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" {
		t.Fatalf("expected locked_account for unknown email, got %v", err)
	}

	// IP lock across accounts blocks valid login from that IP while another IP still works.
	attackerIP := "203.0.113.77"
	var tenTimes []time.Time
	for i := 0; i < 10; i++ {
		tenTimes = append(tenTimes, now)
	}
	seedFailures(t, db, attackerIP, "other@example.invalid", tenTimes)
	_, _, _, err = svc.Login(attackerIP, email, pw)
	if !errors.As(err, &lockErr) || lockErr.Reason != "locked_ip" {
		t.Fatalf("expected locked_ip, got %v", err)
	}
	if _, _, _, err := svc.Login("203.0.113.88", email, pw); err != nil {
		t.Fatalf("different IP should succeed: %v", err)
	}

	// When both IP (15m) and account (24h) are locked, CheckLock reports the longer lock.
	const bothIP, bothAcct = "198.51.100.7", "both@example.invalid"
	var twentyTimes []time.Time
	for i := 0; i < 20; i++ {
		twentyTimes = append(twentyTimes, now.Add(-10*time.Minute+time.Duration(i)*30*time.Second))
	}
	seedFailures(t, db, bothIP, bothAcct, twentyTimes)
	lock, err := svc.CheckLock(bothIP, bothAcct)
	if err != nil || lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds < int((23*time.Hour).Seconds()) {
		t.Fatalf("CheckLock both locked: got lock=%+v err=%v, want locked_account ~24h", lock, err)
	}
}

func TestChangePassword(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := newTestAuthService(t, func() time.Time { return now })

	delayCalls := 0
	svc.FailureDelay = func() { delayCalls++ }

	email := "alice@example.invalid"
	oldPw := "red barn on maple road"
	newPw := "green tractor by the creek"
	user, err := svc.CreateUser(email, "Alice", oldPw)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	_, tok1, _, err := svc.Login("198.51.100.1", email, oldPw)
	if err != nil {
		t.Fatalf("Login 1: %v", err)
	}
	_, tok2, _, err := svc.Login("198.51.100.2", email, oldPw)
	if err != nil {
		t.Fatalf("Login 2: %v", err)
	}

	// Unchanged & policy violation rejected without rotating session.
	if _, _, err := svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, oldPw); !errors.Is(err, ErrPasswordUnchanged) {
		t.Fatalf("same password: got %v, want ErrPasswordUnchanged", err)
	}
	var policyErr *PasswordPolicyError
	if _, _, err := svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, "alice@example.invalid2026!"); !errors.As(err, &policyErr) {
		t.Fatalf("policy violation: got %v, want *PasswordPolicyError", err)
	}

	// Wrong and empty current passwords both count toward lockout and invoke FailureDelay.
	badCurrents := []string{"", "wrong password", "", "wrong password", ""}
	for i, cur := range badCurrents {
		if _, _, err := svc.ChangePassword("198.51.100.10", user.ID, tok1, cur, newPw); !errors.Is(err, ErrWrongCurrentPassword) {
			t.Fatalf("bad current %d (%q): got %v, want ErrWrongCurrentPassword", i+1, cur, err)
		}
	}
	if delayCalls != 5 {
		t.Fatalf("delayCalls = %d, want 5", delayCalls)
	}

	// 6th attempt hits locked_account (with delay) and shares lockout with Login.
	var lockErr *LockError
	if _, _, err := svc.ChangePassword("198.51.100.11", user.ID, tok1, oldPw, newPw); !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" {
		t.Fatalf("locked ChangePassword: got %v, want locked_account", err)
	}
	if delayCalls != 6 {
		t.Fatalf("delayCalls after locked attempt = %d, want 6", delayCalls)
	}
	if _, _, _, err := svc.Login("198.51.100.12", email, oldPw); !errors.As(err, &lockErr) || lockErr.Reason != "locked_account" {
		t.Fatalf("Login should share lockout: got %v", err)
	}

	// After lock expires, success rotates session, revokes all old sessions, and updates password.
	now = now.Add(15*time.Minute + time.Second)
	rotatedToken, maxAge, err := svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, newPw)
	if err != nil || rotatedToken == "" || rotatedToken == tok1 || rotatedToken == tok2 || maxAge != SessionAbsoluteDuration {
		t.Fatalf("ChangePassword success: token=%q maxAge=%v err=%v", rotatedToken, maxAge, err)
	}
	if _, err := svc.ValidateSession(tok1); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("old requesting session still valid: %v", err)
	}
	if _, err := svc.ValidateSession(tok2); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("other browser session still valid: %v", err)
	}
	if got, err := svc.ValidateSession(rotatedToken); err != nil || got.ID != user.ID {
		t.Fatalf("rotated session invalid: user=%v err=%v", got, err)
	}
	if _, _, _, err := svc.Login("198.51.100.3", email, oldPw); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password still logs in: %v", err)
	}
	if _, _, _, err := svc.Login("198.51.100.3", email, newPw); err != nil {
		t.Fatalf("new password login failed: %v", err)
	}
}
