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
	cases := []struct {
		name, pw, email, user string
		wantErr               bool
	}{
		{"valid passphrase", pw, "", "", false},
		{"long phrase w/ name", "alice walked to the green creek at dusk", "", "", false},
		{"too short", "short9chr", "", "", true},
		{"too long", strings.Repeat("a", 201), "", "", true},
		{"common exact", "password123", "", "", true},
		{"common affixed", "999welcome!!!2026", "", "", true},
		{"repeated char", "aaaaaaaaaaaa", "", "", true},
		{"digit sequence", "1234567890extra", "", "", true},
		{"email local", "alice123456", "", "Someone", true},
		{"email close variant", "myalice99!!", "", "Someone", true},
		{"full+short-local email", "A@B.CO2026!", "a@b.co", "Someone", true},
		{"leading-digit email", "42bob@example.invalid99!", "42bob@example.invalid", "Someone", true},
		{"user name", "antonio2026!", "user@example.invalid", "Antonio", true},
		{"few distinct chars", "abababababab", "", "", true},
	}
	for _, tc := range cases {
		err := ValidatePassword(tc.pw, cmp.Or(tc.email, defEmail), cmp.Or(tc.user, defName))
		var pe *PasswordPolicyError
		if got := errors.As(err, &pe); got != tc.wantErr || (!tc.wantErr && err != nil) {
			t.Errorf("%s: err=%v, wantErr=%v", tc.name, err, tc.wantErr)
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

	for _, tc := range []struct {
		name      string
		times     []int64
		rule      lockRule
		nowOffset time.Duration
		wantSecs  int
	}{
		{"short trigger", shortRun, accountShortLockRule, 14 * time.Minute, 900},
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
	for i := range RateLimitMax {
		if !svc.AllowRequest("198.51.100.5") {
			t.Fatalf("req %d should be allowed", i+1)
		}
	}
	now = now.Add(time.Millisecond)
	for i := range 25 {
		if svc.AllowRequest("198.51.100.5") {
			t.Fatalf("flood req %d should be rejected", i+1)
		}
	}
	now = now.Add(RateLimitWindow)
	if !svc.AllowRequest("198.51.100.5") {
		t.Fatal("rejected flood must not extend rate limit window")
	}
}

func testAuthService(t *testing.T, db *sql.DB) {
	now := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	svc := NewAuthService(&repos.AuthRepo{DB: db})
	delayCalls := 0
	svc.Now = func() time.Time { return now }
	svc.FailureDelay = func() { delayCalls++ }

	seedFailures := func(t *testing.T, ip, acct string, n int, start time.Time, step time.Duration) {
		t.Helper()
		for i := range n {
			testdb.MustExec(t, db,
				`INSERT INTO login_attempt (at, ip, account, success, reason) VALUES (?, ?, ?, 0, 'bad_credentials')`,
				start.Add(time.Duration(i)*step).UnixMilli(), ip, acct)
		}
	}
	wantDelay := func(t *testing.T, n int) {
		t.Helper()
		if delayCalls != n {
			t.Fatalf("delayCalls = %d, want %d", delayCalls, n)
		}
		delayCalls = 0
	}
	assertLocked := func(t *testing.T, err error, reason string) {
		t.Helper()
		var le *LockError
		if !errors.As(err, &le) || le.Reason != reason || le.RetryAfterSeconds <= 0 {
			t.Fatalf("got %v, want LockError(%q)", err, reason)
		}
	}
	loginErr := func(ip, email, pw string) error { _, _, _, err := svc.Login(ip, email, pw); return err }
	cpErr := func(ip string, uid int, tok, cur, next string) error {
		_, _, err := svc.ChangePassword(ip, uid, tok, cur, next)
		return err
	}

	t.Run("session lifecycle", func(t *testing.T) {
		pw := "red barn on maple road"
		u, err := svc.CreateUser("Alice@Example.INVALID", "Alice", pw)
		testdb.NoErr(t, err)
		if u.Email != "alice@example.invalid" {
			t.Fatalf("email = %q, want lowercase", u.Email)
		}
		wantErr(t, errOf(svc.CreateUser("ALICE@example.invalid", "Alice 2", "green tractor by the creek")), ErrDuplicateEmail)

		user, token, maxAge, err := svc.Login("203.0.113.1", "alice@example.invalid", pw)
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

		// Positive <10m advance does not touch; >10m advance slides timestamps.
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

		// Idle (31d) and absolute (91d) expiries enforced even with tampered expires_at.
		futureMs := now.Add(10 * 24 * time.Hour).UnixMilli()
		for _, tc := range []struct{ created, seen int64 }{
			{now.UnixMilli(), now.Add(-31 * 24 * time.Hour).UnixMilli()},
			{now.Add(-91 * 24 * time.Hour).UnixMilli(), now.UnixMilli()},
		} {
			testdb.MustExec(t, db, "UPDATE session SET created_at = ?, last_seen_at = ?, expires_at = ? WHERE token_hash = ?", tc.created, tc.seen, futureMs, storedHash)
			wantErr(t, errOf(svc.ValidateSession(token)), ErrUnauthorized)
		}
	})

	t.Run("lockout parity, reset, IP block, precedence", func(t *testing.T) {
		email, pw := "lock@example.invalid", "red barn on maple road"
		testdb.NoErr(t, errOf(svc.CreateUser(email, "Lock", pw)))

		// 4 failures -> success resets counters -> 1 wrong-pw calls delay without locking.
		seedFailures(t, "198.51.100.1", email, 4, now, 0)
		testdb.NoErr(t, loginErr("198.51.100.50", email, pw))
		wantErr(t, loginErr("198.51.100.51", email, "wrong password phrase"), ErrInvalidCredentials)
		wantDelay(t, 1)
		if lock, err := svc.CheckLock("198.51.100.52", email); err != nil || lock != nil {
			t.Fatalf("expected unlocked after reset + 1 failure: %+v err=%v", lock, err)
		}

		// 4 more failures -> locked_account + delay -> unlocks after 15m+1s.
		seedFailures(t, "198.51.100.2", email, 4, now, 0)
		assertLocked(t, loginErr("198.51.100.53", email, pw), "locked_account")
		wantDelay(t, 1)
		now = now.Add(15*time.Minute + time.Second)

		// IP block spans accounts; alternate IP succeeds (also proving 15m unlock).
		seedFailures(t, "203.0.113.77", "other@example.invalid", 10, now, 0)
		assertLocked(t, loginErr("203.0.113.77", email, pw), "locked_ip")
		wantDelay(t, 1)
		testdb.NoErr(t, loginErr("203.0.113.88", email, pw))

		// Unknown email: mixed-case Login writes lowercased failure, delays, and locks identically.
		seedFailures(t, "198.51.100.3", "ghost@example.invalid", 4, now, 0)
		wantErr(t, loginErr("198.51.100.98", "Ghost@Example.INVALID", "wrong"), ErrInvalidCredentials)
		wantDelay(t, 1)
		assertLocked(t, loginErr("198.51.100.99", "GHOST@example.invalid", "wrong"), "locked_account")
		wantDelay(t, 1)

		// Both IP (15m) and account (24h) locked -> CheckLock reports the longer lock.
		seedFailures(t, "198.51.100.7", "both@example.invalid", 20, now.Add(-10*time.Minute), 30*time.Second)
		lock, err := svc.CheckLock("198.51.100.7", "both@example.invalid")
		testdb.NoErr(t, err)
		if lock == nil || lock.Reason != "locked_account" || lock.RetryAfterSeconds < int((23*time.Hour).Seconds()) {
			t.Fatalf("CheckLock both locked = %+v, want locked_account ~24h", lock)
		}
	})

	t.Run("change password rules, shared lockout, rotation", func(t *testing.T) {
		email, oldPw, newPw := "pw@example.invalid", "red barn on maple road", "green tractor by the creek"
		user, err := svc.CreateUser(email, "PW", oldPw)
		testdb.NoErr(t, err)
		_, tok1, _, err := svc.Login("198.51.100.1", email, oldPw)
		testdb.NoErr(t, err)
		tok2 := "second-browser-raw-token"
		testdb.MustExec(t, db, "INSERT INTO session (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?)",
			HashToken(tok2), user.ID, now.UnixMilli(), now.UnixMilli(), now.Add(SessionIdleDuration).UnixMilli())

		wantErr(t, cpErr("198.51.100.1", user.ID, tok1, oldPw, oldPw), ErrPasswordUnchanged)

		// 3 seeded + 1 empty + 1 wrong current -> both delay and trip shared lockout with Login.
		seedFailures(t, "198.51.100.10", email, 3, now, 0)
		for _, cur := range []string{"", "wrong password"} {
			wantErr(t, cpErr("198.51.100.10", user.ID, tok1, cur, newPw), ErrWrongCurrentPassword)
		}
		wantDelay(t, 2)
		assertLocked(t, cpErr("198.51.100.11", user.ID, tok1, oldPw, newPw), "locked_account")
		wantDelay(t, 1)
		assertLocked(t, loginErr("198.51.100.12", email, oldPw), "locked_account")
		wantDelay(t, 1)

		// After lock expires, rotation revokes both old sessions and replaces the password.
		now = now.Add(15*time.Minute + time.Second)
		rotated, maxAge, err := svc.ChangePassword("198.51.100.1", user.ID, tok1, oldPw, newPw)
		testdb.NoErr(t, err)
		if rotated == "" || rotated == tok1 || rotated == tok2 || maxAge != SessionAbsoluteDuration {
			t.Fatalf("ChangePassword success: rotated=%q maxAge=%v", rotated, maxAge)
		}
		for _, oldTok := range []string{tok1, tok2} {
			wantErr(t, errOf(svc.ValidateSession(oldTok)), ErrUnauthorized)
		}
		if got, err := svc.ValidateSession(rotated); err != nil || got.ID != user.ID {
			t.Fatalf("rotated session invalid: user=%v err=%v", got, err)
		}
		wantErr(t, loginErr("198.51.100.3", email, oldPw), ErrInvalidCredentials)
		wantDelay(t, 1)
		testdb.NoErr(t, loginErr("198.51.100.3", email, newPw))
	})
}
