package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseBackupInterval(t *testing.T) {
	t.Run("defaults and valid values", func(t *testing.T) {
		for _, tc := range []struct {
			raw  string
			want time.Duration
		}{
			{"", 24 * time.Hour},
			{"   ", 24 * time.Hour},
			{"0", 0},
			{"0s", 0},
			{"0m", 0},
			{"12h", 12 * time.Hour},
			{"30m", 30 * time.Minute},
			{" 500ms ", 500 * time.Millisecond},
		} {
			got, err := parseBackupInterval(tc.raw)
			if err != nil {
				t.Errorf("parseBackupInterval(%q) unexpected error: %v", tc.raw, err)
				continue
			}
			if got != tc.want {
				t.Errorf("parseBackupInterval(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		}
	})

	t.Run("invalid and negative values", func(t *testing.T) {
		for _, raw := range []string{"-1h", "-5s", "-1ms", "daily", "abc", "1d", "24"} {
			if got, err := parseBackupInterval(raw); err == nil {
				t.Errorf("parseBackupInterval(%q) = %v, want error", raw, got)
			}
		}
	})

	t.Run("resolveBackupInterval reads env", func(t *testing.T) {
		t.Setenv("AYCORN_BACKUP_INTERVAL", "")
		if got, err := resolveBackupInterval(); err != nil || got != 24*time.Hour {
			t.Fatalf("unset AYCORN_BACKUP_INTERVAL: got (%v, %v), want (24h, nil)", got, err)
		}

		t.Setenv("AYCORN_BACKUP_INTERVAL", "0")
		if got, err := resolveBackupInterval(); err != nil || got != 0 {
			t.Fatalf("zero AYCORN_BACKUP_INTERVAL: got (%v, %v), want (0, nil)", got, err)
		}

		t.Setenv("AYCORN_BACKUP_INTERVAL", "-10m")
		if _, err := resolveBackupInterval(); err == nil {
			t.Fatal("negative AYCORN_BACKUP_INTERVAL: expected error")
		}
	})
}

func TestBackupSchedulerRotationAndShutdown(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "app.db")
	t.Setenv("AYCORN_DB", dbPath)
	t.Setenv("AYCORN_BACKUP_KEEP", "2")

	db, _, err := openAndMigrateDB()
	if err != nil {
		t.Fatalf("openAndMigrateDB: %v", err)
	}
	defer db.Close()

	backupDir := resolveBackupDir(dbPath)
	if err := ensurePrivateDir(backupDir); err != nil {
		t.Fatalf("ensurePrivateDir: %v", err)
	}

	// Plant older non-auto snapshots that scheduled rotation must never evict.
	preserved := []string{
		filepath.Join(backupDir, "app-20200101-000000.db"),
		filepath.Join(backupDir, "app-20200101-000000-pre-v5.db"),
		filepath.Join(backupDir, "app-20200101-000000-pre-restore.db"),
	}
	for _, p := range preserved {
		if err := os.WriteFile(p, []byte("keep"), 0o600); err != nil {
			t.Fatalf("write preserved backup %s: %v", p, err)
		}
	}

	// interval=0 disables scheduling cleanly without creating any auto backups.
	disabledDone := startBackupScheduler(context.Background(), db, dbPath, 0)
	select {
	case <-disabledDone:
	case <-time.After(time.Second):
		t.Fatal("disabled scheduler did not return closed channel immediately")
	}
	if matches, _ := filepath.Glob(filepath.Join(backupDir, "app-*-auto.db")); len(matches) != 0 {
		t.Fatalf("disabled scheduler created snapshots: %v", matches)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	interval := 30 * time.Millisecond
	done := startBackupScheduler(ctx, db, dbPath, interval)

	// First automatic snapshot runs after one full interval, not immediately at boot.
	if matches, _ := filepath.Glob(filepath.Join(backupDir, "app-*-auto.db")); len(matches) != 0 {
		t.Fatalf("scheduler created an immediate boot snapshot: %v", matches)
	}

	// Wait until at least 4 distinct auto snapshot files have been produced so
	// rotation to AYCORN_BACKUP_KEEP=2 has definitely run.
	seen := make(map[string]struct{})
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		matches, err := filepath.Glob(filepath.Join(backupDir, "app-*-auto.db"))
		if err != nil {
			t.Fatalf("glob auto backups: %v", err)
		}
		for _, m := range matches {
			seen[m] = struct{}{}
		}
		if len(seen) >= 4 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(seen) < 4 {
		t.Fatalf("expected at least 4 distinct scheduled backups before deadline, saw %d", len(seen))
	}

	// Stop the scheduler and ensure it exits promptly.
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not stop cleanly on context cancel")
	}

	// Verify backupDir permissions (0700) and retained auto backups (keep=2, mode 0600, valid SQLite).
	dirInfo, err := os.Stat(backupDir)
	if err != nil {
		t.Fatalf("stat backupDir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Errorf("backupDir mode = %o, want 0700", perm)
	}

	autoMatches, err := filepath.Glob(filepath.Join(backupDir, "app-*-auto.db"))
	if err != nil {
		t.Fatalf("glob final auto backups: %v", err)
	}
	if len(autoMatches) != 2 {
		t.Fatalf("retained auto backups = %d (%v), want 2", len(autoMatches), autoMatches)
	}
	for _, p := range autoMatches {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat %s: %v", p, err)
		}
		if perm := fi.Mode().Perm(); perm != 0o600 {
			t.Errorf("%s mode = %o, want 0600", p, perm)
		}
		if err := integrityCheck(p); err != nil {
			t.Errorf("%s failed integrityCheck: %v", p, err)
		}
	}

	// Preserved manual / pre-migration / pre-restore snapshots must still exist.
	for _, p := range preserved {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("non-auto backup %s was unexpectedly removed: %v", p, err)
		}
	}

	// Manual / pre-migration rotation must never evict scheduled snapshots.
	rotateBackups(backupDir, 1)
	if got, _ := filepath.Glob(filepath.Join(backupDir, "app-*-auto.db")); len(got) != len(autoMatches) {
		t.Fatalf("non-auto rotation removed auto backups: before=%v after=%v", autoMatches, got)
	}
	if _, err := os.Stat(preserved[0]); err != nil {
		t.Errorf("newest non-auto backup %s removed by rotation: %v", preserved[0], err)
	}

	// No further snapshots should be written after context cancellation.
	time.Sleep(80 * time.Millisecond)
	afterCancel, err := filepath.Glob(filepath.Join(backupDir, "app-*-auto.db"))
	if err != nil {
		t.Fatalf("glob after cancel: %v", err)
	}
	if len(afterCancel) != len(autoMatches) {
		t.Fatalf("auto backups changed after cancel: before=%v after=%v", autoMatches, afterCancel)
	}
	for i := range autoMatches {
		if afterCancel[i] != autoMatches[i] {
			t.Fatalf("auto backup written after cancel: before=%v after=%v", autoMatches, afterCancel)
		}
	}
}

func TestGetBackupEndpoint(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "app.db")
	t.Setenv("AYCORN_DB", dbPath)

	db, _, err := openAndMigrateDB()
	if err != nil {
		t.Fatalf("openAndMigrateDB: %v", err)
	}
	defer db.Close()

	a := newApp(db)
	a.dbPath = dbPath
	a.authService.FailureDelay = func() {}
	handler := a.routes()

	// 1. Unauthenticated request -> 401 with Cache-Control: no-store.
	unauthReq := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/backup", nil)
	unauthRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated GET /api/backup = %d, want 401", unauthRec.Code)
	}
	if got := unauthRec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("401 Cache-Control = %q, want no-store", got)
	}

	// 2. Create user, sign in, seed domain rows + all 4 scrubbed auth credential tables.
	email := "backup@example.invalid"
	pw := "cedar harbor lantern bridge"
	user, err := a.authService.CreateUser(email, "Backup User", pw)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	cookie := loginTestUser(t, handler, email, pw)

	_, openStageID, _, _, _, checklistID, typeID := seedWorkflowAndProject(t, db, "Backup Project")
	if _, err := db.Exec(
		`INSERT INTO task (name, body, checklist, stage, type, priority) VALUES ('Keep This Task', '[]', ?, ?, ?, 'High');`,
		checklistID, openStageID, typeID,
	); err != nil {
		t.Fatalf("insert task: %v", err)
	}

	nowMs := time.Now().UnixMilli()
	if _, err := db.Exec(
		`INSERT INTO api_token (user_id, name, token_prefix, token_hash, created_at) VALUES (?, 'CLI', 'ayc_test', 'pat-hash-1', ?);`,
		user.ID, nowMs,
	); err != nil {
		t.Fatalf("insert api_token: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO oauth_client (client_id, client_name, redirect_uris, created_at) VALUES ('client-1', 'Test Client', '["http://localhost/cb"]', ?);`,
		nowMs,
	); err != nil {
		t.Fatalf("insert oauth_client: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO oauth_auth_code (code_hash, family_id, client_id, user_id, redirect_uri, code_challenge, created_at, expires_at) VALUES ('code-hash-1', 'fam-1', 'client-1', ?, 'http://localhost/cb', 'chal', ?, ?);`,
		user.ID, nowMs, nowMs+60000,
	); err != nil {
		t.Fatalf("insert oauth_auth_code: %v", err)
	}
	if _, err := db.Exec(
		`INSERT INTO oauth_token (family_id, client_id, user_id, access_token_hash, refresh_token_hash, created_at, access_expires_at, refresh_expires_at) VALUES ('fam-1', 'client-1', ?, 'acc-hash-1', 'ref-hash-1', ?, ?, ?);`,
		user.ID, nowMs, nowMs+60000, nowMs+120000,
	); err != nil {
		t.Fatalf("insert oauth_token: %v", err)
	}

	dispositionRe := regexp.MustCompile(`^attachment; filename="aycorn-\d{8}-\d{6}\.db"$`)

	verifyBackupPayload := func(t *testing.T, rec *httptest.ResponseRecorder, label string) {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d (%s), want 200", label, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", label, got)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("%s: Content-Type = %q, want application/octet-stream", label, got)
		}
		if got := rec.Header().Get("Content-Disposition"); !dispositionRe.MatchString(got) {
			t.Errorf("%s: Content-Disposition = %q, want attachment; filename=\"aycorn-YYYYMMDD-HHMMSS.db\"", label, got)
		}
		raw := rec.Body.Bytes()
		if gotLen, err := strconv.Atoi(rec.Header().Get("Content-Length")); err != nil || gotLen != len(raw) {
			t.Errorf("%s: Content-Length = %q (err=%v), body len = %d", label, rec.Header().Get("Content-Length"), err, len(raw))
		}

		dlPath := filepath.Join(t.TempDir(), "downloaded.db")
		if err := os.WriteFile(dlPath, raw, 0o600); err != nil {
			t.Fatalf("%s: write downloaded db: %v", label, err)
		}
		if err := integrityCheck(dlPath); err != nil {
			t.Fatalf("%s: integrityCheck failed: %v", label, err)
		}

		snapDB, err := sql.Open("sqlite", dlPath)
		if err != nil {
			t.Fatalf("%s: open downloaded db: %v", label, err)
		}
		defer snapDB.Close()

		var gotEmail, gotProject, gotTask string
		if err := snapDB.QueryRow(`SELECT email FROM user WHERE id = ?;`, user.ID).Scan(&gotEmail); err != nil || gotEmail != email {
			t.Errorf("%s: user row = (%q, %v), want %q", label, gotEmail, err, email)
		}
		if err := snapDB.QueryRow(`SELECT name FROM project WHERE name = 'Backup Project';`).Scan(&gotProject); err != nil || gotProject != "Backup Project" {
			t.Errorf("%s: project row = (%q, %v), want 'Backup Project'", label, gotProject, err)
		}
		if err := snapDB.QueryRow(`SELECT name FROM task WHERE name = 'Keep This Task';`).Scan(&gotTask); err != nil || gotTask != "Keep This Task" {
			t.Errorf("%s: task row = (%q, %v), want 'Keep This Task'", label, gotTask, err)
		}

		for _, table := range []string{"session", "api_token", "oauth_auth_code", "oauth_token"} {
			var count int
			if err := snapDB.QueryRow("SELECT COUNT(*) FROM " + table + ";").Scan(&count); err != nil {
				t.Errorf("%s: count %s: %v", label, table, err)
				continue
			}
			if count != 0 {
				t.Errorf("%s: table %s has %d rows, want 0", label, table, count)
			}
		}
	}

	assertNoTempDownloadDirs := func(t *testing.T) {
		t.Helper()
		backupDir := resolveBackupDir(dbPath)
		entries, err := os.ReadDir(backupDir)
		if err != nil && !os.IsNotExist(err) {
			t.Fatalf("read backupDir: %v", err)
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".aycorn-download-") {
				t.Errorf("leftover temp download entry in %s: %s", backupDir, e.Name())
			}
		}
	}

	// 3. Single authenticated download.
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/backup", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	verifyBackupPayload(t, rec, "single download")
	assertNoTempDownloadDirs(t)

	// Confirm the live DB's active credentials were NOT modified.
	for _, table := range []string{"session", "api_token", "oauth_auth_code", "oauth_token"} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM " + table + ";").Scan(&count); err != nil {
			t.Fatalf("count live %s: %v", table, err)
		}
		if count == 0 {
			t.Errorf("live DB table %s was unexpectedly cleared", table)
		}
	}

	// 4. Concurrent authenticated downloads must all succeed and clean up temp dirs.
	const workers = 5
	recs := make([]*httptest.ResponseRecorder, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := httptest.NewRequest(http.MethodGet, "http://localhost:8000/api/backup", nil)
			r.AddCookie(cookie)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			recs[idx] = w
		}(i)
	}
	wg.Wait()

	for i, w := range recs {
		verifyBackupPayload(t, w, fmt.Sprintf("concurrent download %d", i))
	}
	assertNoTempDownloadDirs(t)
}
