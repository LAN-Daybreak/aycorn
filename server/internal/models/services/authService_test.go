package services

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func seedFailures(t *testing.T, db *sql.DB, ip, account string, n int, start time.Time, step time.Duration) {
	t.Helper()
	for i := 0; i < n; i++ {
		mustExec(t, db,
			`INSERT INTO login_attempt (at, ip, account, success, reason) VALUES (?, ?, ?, 0, 'bad_credentials')`,
			start.Add(time.Duration(i)*step).UnixMilli(), ip, account,
		)
	}
}

func TestPasswordHashingAndPolicy(t *testing.T) {
	pw := "red barn on maple road"
	h1, err := HashPassword(pw)
	noErr(t, err)
	h2, err := HashPassword(pw)
	noErr(t, err)
	if !strings.HasPrefix(h1, "scrypt$") || len(strings.Split(h1, "$")) != 3 || h1 == h2 {
		t.Fatalf("bad hash or reused salt: h1=%q h2=%q", h1, h2)
	}
	if !VerifyPassword(pw, h1) || VerifyPassword("wrong", h1) || VerifyPassword(pw, "bad") || VerifyPassword(pw, "scrypt$abc$def") {
		t.Fatal("VerifyPassword mismatch")
	}

	const defEmail, defName = "alice@example.invalid", "Alice"
	cases := []struct {
		name, pw, email, user string
		wantErr               bool
	}{
		{"valid passphrase", pw, "", "", false},
		{"long phrase w/ name", "alice walked to the green creek at dusk", "", "", false},
		{"too short", "short9chr", "", "", true},
		{"too long", strings.Repeat("a", 201), "", "", true},
		{"common exact", "password123", "", "", true},
		{"common trailing", "password!!!2026", "", "", true},
		{"common leading", "999welcome123", "", "", true},
		{"repeated char", "aaaaaaaaaaaa", "", "", true},
		{"digit sequence", "1234567890extra", "", "", true},
		{"alpha sequence", "abcdefghij99", "", "", true},
		{"email local", "alice123456", "", "Someone", true},
		{"email close variant", "myalice99!!", "", "Someone", true},
		{"full email mixed+suffix", "Alice@Example.Invalid2026!", "", "Someone", true},
		{"leading-digit email", "42bob@example.invalid99!", "42bob@example.invalid", "Someone", true},
		{"short-local email", "a@b.co123456", "a@b.co", "Someone", true},
		{"user name", "antonio2026!", "user@example.invalid", "Antonio", true},
		{"few distinct chars", "abababababab", "", "", true},
	}
	for _, tc := range cases {
		email, user := tc.email, tc.user
		if email == "" {
			email = defEmail
		}
		if user == "" {
			user = defName
		}
		err := ValidatePassword(tc.pw, email, user)
		var policyErr *PasswordPolicyError
		if tc.wantErr && !errors.As(err, &policyErr) {
			t.Errorf("%s: got %T (%v), want *PasswordPolicyError", tc.name, err, err)
		} else if !tc.wantErr && err != nil {
			t.Errorf("%s: unexpected error %v", tc.name, err)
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
		wantSecs  int
	}{
		{"short trigger", shortRun, accountShortLockRule, 14 * time.Minute, 900},
		{"short holds after oldest ages out", shortRun, accountShortLockRule, 15 * time.Minute, 840},
		{"short 1s left", shortRun, accountShortLockRule, 28*time.Minute + 59*time.Second, 1},
		{"short expired", shortRun, accountShortLockRule, 29 * time.Minute, 0},
		{"spread no lock", spreadRun, accountShortLockRule, 16 * time.Minute, 0},
		{"long holds after wave 0 ages out", longRun, accountLongLockRule, 24*time.Hour + time.Minute, int((22*time.Hour + 59*time.Minute) / time.Second)},
		{"long 1s left", longRun, accountLongLockRule, 46*time.Hour + 59*time.Minute + 59*time.Second, 1},
		{"long expired", longRun, accountLongLockRule, 47 * time.Hour, 0},
	}
	for _, tc := range cases {
		nowMs := base.Add(tc.nowOffset).UnixMilli()
		until := lockedUntilFromTimes(tc.times, tc.rule, nowMs)
		if tc.wantSecs == 0 {
			if until != 0 {
				t.Errorf("%s: got until=%d, want 0", tc.name, until)
			}
		} else if until == 0 || retryAfterSeconds(until, nowMs) != tc.wantSecs {
			t.Errorf("%s: got until=%d secs=%d, want %ds", tc.name, until, retryAfterSeconds(until, nowMs), tc.wantSecs)
		}
	}

	now := base
	svc := &AuthService{Now: func() time.Time { return now }}
	for i := 0; i < RateLimitMax; i++ {
		if !svc.AllowRequest("198.51.100.5") {
			t.Fatalf("req %d should be allowed", i+1)
		}
	}
	now = now.Add(time.Millisecond)
	for i := 0; i < 25; i++ {
		if svc.AllowRequest("198.51.100.5") {
			t.Fatalf("flood req %d should be rejected", i+1)
		}
	}
	now = now.Add(RateLimitWindow)
	if !svc.AllowRequest("198.51.100.5") {
		t.Fatal("rejected flood must not extend rate limit window")
	}
}

func TestAuthServiceIntegration(t *testing.T) {
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	db := testdb.Open(t, 0)
	repo := &repos.AuthRepo{DB: db}
	svc := NewAuthService(repo)
	if svc.FailureDelay == nil {
		t.Fatal("NewAuthService must configure default FailureDelay")
	}
	delayCalls := 0
	svc.Now = func() time.Time { return now }
	svc.FailureDelay = func() { delayCalls++ }

	assertLocked := func(t *testing.T, err error, wantReason string) {
		t.Helper()
		var lockErr *LockError
		if !errors.As(err, &lockErr) || lockErr.Reason != wantReason || lockErr.RetryAfterSeconds <= 0 {
			t.Fatalf("got %v, want LockError(%q)", err, wantReason)
		}
	}

	t.Run("user and session lifecycle", func(t *testing.T) {
		pw := "red barn on maple road"
		u, err := svc.CreateUser("Alice@Example.INVALID", "Alice", pw)
		noErr(t, err)
		if u.Email != "alice@example.invalid" {
			t.Fatalf("email = %q, want lowercase", u.Email)
		}
		_, err = svc.CreateUser("ALICE@example.invalid", "Alice Two", "green tractor by the creek")
		wantErr(t, err, ErrDuplicateEmail)

		user, token, maxAge, err := svc.Login("203.0.113.1", "alice@example.invalid", pw)
		noErr(t, err)
		if user.ID != u.ID || maxAge != SessionAbsoluteDuration {
			t.Fatalf("Login: user=%v maxAge=%v", user, maxAge)
		}

		readSess := func() (hash string, lastSeen, expires int64) {
			t.Helper()
			noErr(t, db.QueryRow("SELECT token_hash, last_seen_at, expires_at FROM session WHERE user_id = ?", u.ID).Scan(&hash, &lastSeen, &expires))
			return
		}
		storedHash, initSeen, initExp := readSess()
		if storedHash == token || storedHash != HashToken(token) {
			t.Fatalf("stored hash mismatch: %q", storedHash)
		}

		// No touch within 10m; touch after 15m slides timestamps.
		got, err := svc.ValidateSession(token)
		noErr(t, err)
		if got.ID != u.ID {
			t.Fatalf("ValidateSession user=%v", got)
		}
		if _, seen, exp := readSess(); seen != initSeen || exp != initExp {
			t.Fatalf("unexpected touch within 10m: seen=%d exp=%d", seen, exp)
		}
		now = now.Add(15 * time.Minute)
		_, err = svc.ValidateSession(token)
		noErr(t, err)
		if _, seen, exp := readSess(); seen != now.UnixMilli() || exp != now.UnixMilli()+SessionIdleDuration.Milliseconds() {
			t.Fatalf("expected sliding touch: seen=%d exp=%d", seen, exp)
		}

		// Idle (31d) and absolute (91d) expiries enforced even when expires_at is tampered.
		futureMs := now.Add(10 * 24 * time.Hour).UnixMilli()
		for _, tc := range []struct{ created, seen int64 }{
			{now.UnixMilli(), now.Add(-31 * 24 * time.Hour).UnixMilli()},
			{now.Add(-91 * 24 * time.Hour).UnixMilli(), now.UnixMilli()},
		} {
			mustExec(t, db, "UPDATE session SET created_at = ?, last_seen_at = ?, expires_at = ? WHERE token_hash = ?", tc.created, tc.seen, futureMs, storedHash)
			_, err = svc.ValidateSession(token)
			wantErr(t, err, ErrUnauthorized)
		}
	})

	t.Run("lockout parity, reset, IP block, precedence", func(t *testing.T) {
		email, pw := "lock@example.invalid", "red barn on maple road"
		_, err := svc.CreateUser(email, "Lock", pw)
		noErr(t, err)

		// 4 failures -> success clears counters -> 1 wrong-pw failure calls delay and does not lock.
		seedFailures(t, db, "198.51.100.1", email, 4, now, 0)
		_, _, _, err = svc.Login("198.51.100.50", email, pw)
		noErr(t, err)
		prev := delayCalls
		_, _, _, err = svc.Login("198.51.100.51", email, "wrong password phrase")
		wantErr(t, err, ErrInvalidCredentials)
		if delayCalls != prev+1 {
			t.Fatalf("wrong-pw delay calls = %d, want %d", delayCalls, prev+1)
		}
		if lock, err := svc.CheckLock("198.51.100.52", email); err != nil || lock != nil {
			t.Fatalf("expected unlocked after reset + 1 failure: lock=%+v err=%v", lock, err)
		}

		// 4 more failures -> locked_account + delay -> unlocks after 15m+1s.
		seedFailures(t, db, "198.51.100.2", email, 4, now, 0)
		prev = delayCalls
		_, _, _, err = svc.Login("198.51.100.53", email, pw)
		assertLocked(t, err, "locked_account")
		if delayCalls != prev+1 {
			t.Fatalf("locked delay calls = %d, want %d", delayCalls, prev+1)
		}
		now = now.Add(15*time.Minute + time.Second)

		// IP lock across accounts blocks attacker IP while another IP succeeds (also proves 15m unlock).
		seedFailures(t, db, "203.0.113.77", "other@example.invalid", 10, now, 0)
		_, _, _, err = svc.Login("203.0.113.77", email, pw)
		assertLocked(t, err, "locked_ip")
		_, _, _, err = svc.Login("203.0.113.88", email, pw)
		noErr(t, err)

		// Unknown email: real mixed-case failure writes lowercased row, calls delay, and locks identically.
		seedFailures(t, db, "198.51.100.3", "ghost@example.invalid", 4, now, 0)
		prev = delayCalls
		_, _, _, err = svc.Login("198.51.100.98", "Ghost@Example.INVALID", "wrong")
		wantErr(t, err, ErrInvalidCredentials)
		if delayCalls != prev+1 {
			t.Fatalf("unknown-email delay calls = %d, want %d", delayCalls, prev+1)
		}
		_, _, _, err = svc.Login("198.51.100.99", "GHOST@example.invalid", "wrong")
		assertLocked(t, err, "locked_account")

		// Both IP (15m) and account (24h) locked -> CheckLock reports the longer lock.
		seedFailures(t, db, "198.51.100.7", "both@example.invalid", 20, now.Add(-10*time.Minute), 30*time.Second)
		lock, err := svc.CheckLock("198.51.100.7", "both@example.invalid")
		noErr(t, err)
		if lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds < int((23*time.Hour).Seconds()) {
			t.Fatalf("CheckLock both locked = %+v, want locked_account ~24h", lock)
		}
	})

	t.Run("change password rules, shared lockout, rotation", func(t *testing.T) {
		email, oldPw, newPw := "pw@example.invalid", "red barn on maple road", "green tractor by the creek"
		user, err := svc.CreateUser(email, "PW", oldPw)
		noErr(t, err)
		_, tok1, _, err := svc.Login("198.51.100.1", email, oldPw)
		noErr(t, err)
		// Seed a second browser session directly to avoid an extra scrypt Login.
		tok2 := "second-browser-raw-token"
		ok, err := repo.CreateSessionIfPasswordHashMatches(models.Session{
			TokenHash:  HashToken(tok2),
			UserID:     user.ID,
			CreatedAt:  now.UnixMilli(),
			LastSeenAt: now.UnixMilli(),
			ExpiresAt:  now.Add(SessionIdleDuration).UnixMilli(),
		}, user.PasswordHash)
		if err != nil || !ok {
			t.Fatalf("seed second session: ok=%v err=%v", ok, err)
		}

		_, _, err = svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, oldPw)
		wantErr(t, err, ErrPasswordUnchanged)
		var policyErr *PasswordPolicyError
		if _, _, err := svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, "pw@example.invalid2026!"); !errors.As(err, &policyErr) {
			t.Fatalf("policy violation: got %v, want *PasswordPolicyError", err)
		}

		// 3 seeded + 1 empty + 1 wrong current -> both record/delay and trip shared lockout with Login.
		seedFailures(t, db, "198.51.100.10", email, 3, now, 0)
		prev := delayCalls
		for _, cur := range []string{"", "wrong password"} {
			_, _, err = svc.ChangePassword("198.51.100.10", user.ID, tok1, cur, newPw)
			wantErr(t, err, ErrWrongCurrentPassword)
		}
		if delayCalls != prev+2 {
			t.Fatalf("bad current delay calls = %d, want %d", delayCalls, prev+2)
		}
		_, _, err = svc.ChangePassword("198.51.100.11", user.ID, tok1, oldPw, newPw)
		assertLocked(t, err, "locked_account")
		if delayCalls != prev+3 {
			t.Fatalf("locked ChangePassword delay calls = %d, want %d", delayCalls, prev+3)
		}
		_, _, _, err = svc.Login("198.51.100.12", email, oldPw)
		assertLocked(t, err, "locked_account")

		// After lock expires, rotation revokes both old sessions and replaces the password.
		now = now.Add(15*time.Minute + time.Second)
		rotated, maxAge, err := svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, newPw)
		noErr(t, err)
		if rotated == "" || rotated == tok1 || rotated == tok2 || maxAge != SessionAbsoluteDuration {
			t.Fatalf("ChangePassword success: rotated=%q maxAge=%v", rotated, maxAge)
		}
		for _, oldTok := range []string{tok1, tok2} {
			_, err = svc.ValidateSession(oldTok)
			wantErr(t, err, ErrUnauthorized)
		}
		if got, err := svc.ValidateSession(rotated); err != nil || got.ID != user.ID {
			t.Fatalf("rotated session invalid: user=%v err=%v", got, err)
		}
		_, _, _, err = svc.Login("198.51.100.3", email, oldPw)
		wantErr(t, err, ErrInvalidCredentials)
		_, _, _, err = svc.Login("198.51.100.3", email, newPw)
		noErr(t, err)
	})
}
