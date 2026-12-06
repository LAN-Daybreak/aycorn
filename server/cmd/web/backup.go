package main

import (
	"database/sql"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
)

// defaultBackupKeep is how many rotating snapshots to retain in the backups dir
// when AYCORN_BACKUP_KEEP is unset.
const defaultBackupKeep = 10

// resolveBackupDir returns the directory snapshots live in: a "backups" folder
// alongside the DB file. So `make dev` snapshots land in server/backups/ and an
// installed binary's land next to its app.db under the OS config dir.
func resolveBackupDir(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), "backups")
}

// timestampedName builds a snapshot filename like app-20060102-150405<suffix>.db.
func timestampedName(suffix string) string {
	return fmt.Sprintf("app-%s%s.db", time.Now().Format("20060102-150405"), suffix)
}

// backupKeep reads the retention count from AYCORN_BACKUP_KEEP (0 = keep all),
// falling back to defaultBackupKeep.
func backupKeep() int {
	if v := os.Getenv("AYCORN_BACKUP_KEEP"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return defaultBackupKeep
}

// ensurePrivateDir creates dir with 0700 permissions and tightens an existing
// directory owned by Aycorn to 0700 so database and backup files are accessible
// only to the owning user.
func ensurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}

// hardenDBFiles sets 0600 permissions on the SQLite database file and its
// WAL/SHM sidecar files if present.
func hardenDBFiles(dbPath string) error {
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		if err := os.Chmod(p, 0o600); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// snapshot writes a consistent, defragmented copy of the live DB to dest using
// SQLite's VACUUM INTO (safe even while the DB is in use, journal-mode agnostic).
// VACUUM INTO refuses to overwrite, so we guard explicitly for a clearer error.
func snapshot(db *sql.DB, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("refusing to overwrite existing file %s", dest)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
		return err
	}
	if _, err := db.Exec("VACUUM INTO ?", dest); err != nil {
		return fmt.Errorf("snapshot to %s: %w", dest, err)
	}
	if err := os.Chmod(dest, 0o600); err != nil {
		return fmt.Errorf("chmod snapshot %s: %w", dest, err)
	}
	return nil
}

// rotateBackups keeps only the newest keep snapshots matching app-*.db in dir,
// deleting the rest. keep <= 0 means keep everything. The timestamp in each
// filename is fixed-width, so a lexical sort is chronological.
func rotateBackups(dir string, keep int) {
	if keep <= 0 {
		return
	}
	matches, err := filepath.Glob(filepath.Join(dir, "app-*.db"))
	if err != nil {
		log.Printf("backup rotation: %v", err)
		return
	}
	if len(matches) <= keep {
		return
	}
	sort.Strings(matches)
	for _, old := range matches[:len(matches)-keep] {
		if err := os.Remove(old); err != nil {
			log.Printf("backup rotation: could not remove %s: %v", old, err)
		}
	}
}

// latestMigrationVersion returns the highest migration version embedded in the
// binary, parsed from the leading NNNNN of each sql/*.sql filename.
func latestMigrationVersion() (int64, error) {
	entries, err := fs.ReadDir(migrations.Files, "sql")
	if err != nil {
		return 0, err
	}
	var latest int64
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		idx := strings.IndexByte(name, '_')
		if idx <= 0 {
			continue
		}
		n, err := strconv.ParseInt(name[:idx], 10, 64)
		if err != nil {
			continue
		}
		if n > latest {
			latest = n
		}
	}
	return latest, nil
}

// backupBeforeMigrate snapshots the DB before any pending migration runs, so an
// upgrade can never silently lose data. No-op when the DB is already at the
// latest version. On failure it returns an error — the caller aborts startup
// rather than migrate unprotected.
func backupBeforeMigrate(db *sql.DB, dbPath string) error {
	current, err := goose.GetDBVersion(db)
	if err != nil {
		return err
	}
	latest, err := latestMigrationVersion()
	if err != nil {
		return err
	}
	if current >= latest {
		return nil
	}
	dir := resolveBackupDir(dbPath)
	if err := ensurePrivateDir(dir); err != nil {
		return fmt.Errorf("pre-migration backup dir: %w", err)
	}
	dest := filepath.Join(dir, timestampedName(fmt.Sprintf("-pre-v%d", latest)))
	if err := snapshot(db, dest); err != nil {
		return fmt.Errorf("pre-migration backup failed (refusing to migrate unprotected): %w", err)
	}
	rotateBackups(dir, backupKeep())
	log.Printf("Pre-migration backup written to %s (db v%d → v%d)", dest, current, latest)
	return nil
}

// runBackup handles `aycorn backup [dest]`: a clean, on-demand snapshot. With no
// dest it writes a rotating, timestamped file into the backups dir.
func runBackup(args []string) error {
	dbPath, err := resolveDBPath()
	if err != nil {
		return err
	}
	if fi, err := os.Stat(dbPath); err != nil || fi.Size() == 0 {
		return fmt.Errorf("no database at %s to back up", dbPath)
	}

	db, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}
	defer db.Close()

	var dest string
	rotate := false
	if len(args) > 0 && args[0] != "" {
		dest = args[0]
	} else {
		dir := resolveBackupDir(dbPath)
		if err := ensurePrivateDir(dir); err != nil {
			return err
		}
		dest = filepath.Join(dir, timestampedName(""))
		rotate = true
	}

	if err := snapshot(db, dest); err != nil {
		return err
	}
	if rotate {
		rotateBackups(resolveBackupDir(dbPath), backupKeep())
	}

	abs, err := filepath.Abs(dest)
	if err != nil {
		abs = dest
	}
	fmt.Printf("Backup written to %s\n", abs)
	return nil
}

// runRestore handles `aycorn restore <src>`: install a snapshot as the live DB
// (for moving to new hardware or rolling back). It validates the snapshot, backs
// up the current DB first so the restore itself is reversible, atomically swaps
// the file in, removes stale WAL/SHM sidecars, and clears active sessions.
func runRestore(args []string) error {
	if len(args) == 0 || args[0] == "" {
		return fmt.Errorf("usage: aycorn restore <snapshot.db>")
	}

	dbPath, err := resolveDBPath()
	if err != nil {
		return err
	}

	// Best-effort guard scoped to the target DB when lsof is available,
	// falling back to process-name detection on minimal containers.
	if dbInUse(dbPath) {
		return fmt.Errorf("an aycorn server appears to be using %s — stop it first (`make stop` or `pkill aycorn`) before restoring", dbPath)
	}

	return restoreDB(args[0], dbPath)
}

func restoreDB(src, dbPath string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("snapshot not found: %s", src)
	}

	dstInfo, dstErr := os.Stat(dbPath)
	if dstErr == nil && os.SameFile(srcInfo, dstInfo) {
		return fmt.Errorf("refusing to restore database onto itself: %s", dbPath)
	}

	if err := integrityCheck(src); err != nil {
		return err
	}

	// Snapshot the current DB first so restore is reversible.
	if dstErr == nil && dstInfo.Size() > 0 {
		db, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)")
		if err != nil {
			return err
		}
		backupDir := resolveBackupDir(dbPath)
		if err := ensurePrivateDir(backupDir); err != nil {
			db.Close()
			return fmt.Errorf("could not prepare backup directory before restore: %w", err)
		}
		dest := filepath.Join(backupDir, timestampedName("-pre-restore"))
		err = snapshot(db, dest)
		db.Close()
		if err != nil {
			return fmt.Errorf("could not back up current DB before restore: %w", err)
		}
		fmt.Printf("Backed up current database to %s\n", dest)
	}

	if err := atomicRestoreFile(src, dbPath); err != nil {
		return err
	}

	if err := hardenDBFiles(dbPath); err != nil {
		return fmt.Errorf("harden restored DB permissions: %w", err)
	}

	fmt.Printf("Restored %s → %s\n", src, dbPath)
	fmt.Println("All active sessions in the restored database were cleared; users will need to sign in again.")
	fmt.Println("Note: user accounts and passwords now reflect the restored snapshot.")
	fmt.Println("Run `aycorn` to start; migrations will roll the schema forward.")
	return nil
}

// clearRestoredSessions removes any rows from the session table (if present) in
// a restored database so previously revoked or pre-snapshot sessions cannot be
// reactivated after a rollback.
func clearRestoredSessions(dbPath string) error {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	var exists int
	err = db.QueryRow("SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'session';").Scan(&exists)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = db.Exec("DELETE FROM session;")
	return err
}

// integrityCheck opens path as a SQLite DB and runs PRAGMA integrity_check.
func integrityCheck(path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("could not read %s as a SQLite database: %w", path, err)
	}
	if result != "ok" {
		return fmt.Errorf("snapshot failed integrity check: %s", result)
	}
	return nil
}

// dbInUse checks whether another process currently has dbPath (or its WAL) open.
// When lsof is available this is scoped specifically to dbPath (catching both
// installed `aycorn` binaries and `go run ./cmd/web` dev servers without
// blocking restores of an unrelated database). On minimal containers without
// lsof, it falls back to `pgrep -x aycorn`.
func dbInUse(dbPath string) bool {
	if _, err := exec.LookPath("lsof"); err == nil {
		self := os.Getpid()
		for _, target := range []string{dbPath, dbPath + "-wal"} {
			if _, statErr := os.Stat(target); statErr != nil {
				continue
			}
			out, err := exec.Command("lsof", "-t", "--", target).Output()
			if err != nil {
				continue
			}
			for _, field := range strings.Fields(string(out)) {
				pid, err := strconv.Atoi(field)
				if err == nil && pid != self {
					return true
				}
			}
		}
		return false
	}
	return aycornRunning()
}

// aycornRunning best-effort detects an installed aycorn binary by process name.
// Used as a fallback when lsof is not installed. The current process is
// excluded so `aycorn restore` doesn't flag itself.
func aycornRunning() bool {
	out, err := exec.Command("pgrep", "-x", "aycorn").Output()
	if err != nil {
		return false
	}
	self := os.Getpid()
	for _, field := range strings.Fields(string(out)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			continue
		}
		if pid != self {
			return true
		}
	}
	return false
}

// atomicRestoreFile stages src into a 0600 temp file alongside dst, clears any
// restored sessions inside the staged file before swap, removes stale -wal/-shm
// sidecars, and atomically renames the staged file into place.
func atomicRestoreFile(src, dst string) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(dir, ".aycorn-restore-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
			_ = os.Remove(tmpPath + "-wal")
			_ = os.Remove(tmpPath + "-shm")
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	// Clear sessions in the staged temp file BEFORE swapping it into place so
	// a failure leaves the live database untouched and never exposes revoked
	// sessions.
	if err := clearRestoredSessions(tmpPath); err != nil {
		return fmt.Errorf("clear sessions in restored DB: %w", err)
	}
	for _, tmpSidecar := range []string{tmpPath + "-wal", tmpPath + "-shm"} {
		if err := os.Remove(tmpSidecar); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove temp sidecar %s: %w", tmpSidecar, err)
		}
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return err
	}

	// Remove stale destination WAL/SHM sidecars before rename so SQLite can
	// never replay an old WAL onto the newly restored database.
	for _, sidecar := range []string{dst + "-wal", dst + "-shm"} {
		if err := os.Remove(sidecar); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove stale sidecar %s: %w", sidecar, err)
		}
	}

	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return os.Chmod(dst, 0o600)
}
