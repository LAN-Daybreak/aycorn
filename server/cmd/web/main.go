package main

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // Packaged servers may have no system IANA zone database.

	"github.com/pressly/goose/v3"
	"github.com/waseem-polus/aycorn/server/internal/migrations"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	_ "modernc.org/sqlite"
)

// version is set at build time via -ldflags "-X main.version=<tag>".
// Falls back to "dev" for local builds without a tag.
var version = "dev"

// resolveDBPath returns the SQLite file path.
//
// Precedence:
//  1. $AYCORN_DB — explicit override (used by `make dev` and for ad-hoc testing
//     so dev builds don't clobber an installed user DB).
//  2. <os.UserConfigDir()>/aycorn/app.db — the default for installed binaries.
//     macOS:   ~/Library/Application Support/aycorn/app.db
//     Linux:   ~/.config/aycorn/app.db   (or $XDG_CONFIG_HOME/aycorn/app.db)
//     Windows: %AppData%\aycorn\app.db
func resolveDBPath() (string, error) {
	if p := os.Getenv("AYCORN_DB"); p != "" {
		return p, nil
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cfgDir, "aycorn")
	if err := ensurePrivateDir(dir); err != nil {
		return "", err
	}
	return filepath.Join(dir, "app.db"), nil
}

// resolvePort returns the port to listen on.
//
// Precedence:
//  1. --port <n> CLI flag
//  2. $AYCORN_PORT env var
//  3. $PORT env var (set by container platforms such as Deply)
//  4. Default: 8000
func resolvePort() int {
	args := os.Args[1:]
	for i, arg := range args {
		if arg == "--port" && i+1 < len(args) {
			if p, err := strconv.Atoi(args[i+1]); err == nil && p > 0 {
				return p
			}
		}
	}
	for _, env := range []string{"AYCORN_PORT", "PORT"} {
		if p, err := strconv.Atoi(os.Getenv(env)); err == nil && p > 0 {
			return p
		}
	}
	return 8000
}

// resolveHost returns the address to bind to.
//
// Precedence:
//  1. --host <addr> CLI flag
//  2. $AYCORN_HOST env var
//  3. Default: 127.0.0.1 (loopback only — not reachable from other devices)
//
// Aycorn is a localhost-only app by design; only override this if you know
// you want it reachable from other devices (e.g. binding to a Tailscale
// interface address, or "0.0.0.0" for your whole LAN).
func resolveHost() string {
	args := os.Args[1:]
	for i, arg := range args {
		if arg == "--host" && i+1 < len(args) {
			return args[i+1]
		}
	}
	if h := os.Getenv("AYCORN_HOST"); h != "" {
		return h
	}
	return "127.0.0.1"
}

// findAvailablePort tries to bind to startPort, then startPort+1, …, up to 10
// attempts. Returns the bound listener and the port it landed on.
func findAvailablePort(host string, startPort int) (net.Listener, int, error) {
	for port := startPort; port < startPort+10; port++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err == nil {
			return ln, port, nil
		}
	}
	return nil, 0, fmt.Errorf("no available port found in range %d–%d; use --port or $AYCORN_PORT to choose a different one", startPort, startPort+9)
}

type app struct {
	db                *sql.DB
	dbPath            string
	publicURL         string
	trustedProxies    []netip.Prefix
	defaultLocation   *time.Location
	mcpAllowedOrigins map[string]bool

	authService             *services.AuthService
	tokenService            *services.TokenService
	oauthService            *services.OAuthService
	projectService          *services.ProjectService
	projectFolderService    *services.OrderedGroupService
	checklistService        *services.ChecklistService
	taskService             *services.TaskService
	workflowService         *services.WorkflowService
	stageService            *services.StageService
	taskTypeService         *services.TaskTypeService
	taskTypeCategoryService *services.OrderedGroupService
	taskRelationshipService *services.TaskRelationshipService
	attachmentService       *services.AttachmentService
	documentService         *services.DocumentService
	documentLinkService     *services.DocumentLinkService
}

func newApp(db *sql.DB) *app {
	authRepo := &repos.AuthRepo{DB: db}
	tokenRepo := &repos.TokenRepo{DB: db}
	oauthRepo := &repos.OAuthRepo{DB: db}
	projectRepo := &repos.ProjectRepo{DB: db}
	checklistRepo := &repos.ChecklistRepo{DB: db}
	taskRepo := &repos.TaskRepo{DB: db}
	workflowRepo := &repos.WorkflowRepo{DB: db}
	stageRepo := &repos.StageRepo{DB: db}
	taskTypeRepo := &repos.TaskTypeRepo{DB: db}
	taskTypeCategoryRepo := repos.NewTaskTypeCategoryRepo(db)
	taskRelationshipRepo := &repos.TaskRelationshipRepo{DB: db}
	projectFolderRepo := repos.NewProjectFolderRepo(db)
	attachmentRepo := &repos.AttachmentRepo{DB: db}
	documentRepo := &repos.DocumentRepo{DB: db}
	documentLinkRepo := &repos.DocumentLinkRepo{DB: db, DocumentRepo: documentRepo}

	return &app{
		db:              db,
		defaultLocation: time.Local,
		authService:     services.NewAuthService(authRepo),
		tokenService:    services.NewTokenService(tokenRepo, authRepo),
		oauthService:    services.NewOAuthService(oauthRepo, authRepo),
		projectService: &services.ProjectService{
			ProjectRepo:   projectRepo,
			TaskRepo:      taskRepo,
			ChecklistRepo: checklistRepo,
			WorkflowRepo:  workflowRepo,
			StageRepo:     stageRepo,
			FolderRepo:    projectFolderRepo,
		},
		projectFolderService: &services.OrderedGroupService{
			Repo:               projectFolderRepo,
			ErrDefault:         services.ErrDefaultProjectFolder,
			ErrInvalidTransfer: services.ErrInvalidTransferFolder,
		},
		checklistService: &services.ChecklistService{ChecklistRepo: checklistRepo},
		taskService: &services.TaskService{
			TaskRepo:      taskRepo,
			TaskTypeRepo:  taskTypeRepo,
			StageRepo:     stageRepo,
			ProjectRepo:   projectRepo,
			ChecklistRepo: checklistRepo,
			AuthRepo:      authRepo,
		},
		workflowService: &services.WorkflowService{
			WorkflowRepo: workflowRepo,
			ProjectRepo:  projectRepo,
			StageRepo:    stageRepo,
		},
		stageService: &services.StageService{StageRepo: stageRepo},
		taskTypeService: &services.TaskTypeService{
			TaskTypeRepo: taskTypeRepo,
			CategoryRepo: taskTypeCategoryRepo,
		},
		taskTypeCategoryService: &services.OrderedGroupService{
			Repo:               taskTypeCategoryRepo,
			ErrDefault:         services.ErrDefaultTaskTypeCategory,
			ErrInvalidTransfer: services.ErrInvalidTransferCategory,
		},
		taskRelationshipService: &services.TaskRelationshipService{TaskRelationshipRepo: taskRelationshipRepo},
		attachmentService: &services.AttachmentService{
			AttachmentRepo: attachmentRepo,
			TaskRepo:       taskRepo,
		},
		documentService: &services.DocumentService{
			DocumentRepo:     documentRepo,
			DocumentLinkRepo: documentLinkRepo,
			ProjectRepo:      projectRepo,
			TaskRepo:         taskRepo,
		},
		documentLinkService: &services.DocumentLinkService{
			DocumentLinkRepo: documentLinkRepo,
			DocumentRepo:     documentRepo,
			ProjectRepo:      projectRepo,
		},
	}
}

// openAndMigrateDB resolves the database path, opens SQLite with Aycorn's
// standard pragmas, backs up before pending migrations if the DB already
// exists, and applies the embedded migrations.
func openAndMigrateDB() (*sql.DB, string, error) {
	dbPath, err := resolveDBPath()
	if err != nil {
		return nil, "", err
	}

	// Note whether the DB already has data before we open it, so a brand-new
	// DB's first boot doesn't trigger a useless pre-migration backup.
	dbExisted := false
	if fi, err := os.Stat(dbPath); err == nil && fi.Size() > 0 {
		dbExisted = true
	}

	db, err := sql.Open("sqlite", dbPath+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, "", err
	}
	// SQLite allows only one writer at a time; pooling multiple connections
	// just makes concurrent requests race for the write lock and fail with
	// SQLITE_BUSY. Serialize onto a single connection instead.
	db.SetMaxOpenConns(1)

	if err := migrateDB(db, dbPath, dbExisted); err != nil {
		db.Close()
		return nil, "", err
	}
	if err := hardenDBFiles(dbPath); err != nil {
		db.Close()
		return nil, "", err
	}
	return db, dbPath, nil
}

const (
	documentLinksMigration = 20
	userThemeMigration     = 21
)

func migrateDB(db *sql.DB, dbPath string, dbExisted bool) error {
	ctx := context.Background()
	files, err := fs.Sub(migrations.Files, "sql")
	if err != nil {
		return err
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, files)
	if err != nil {
		return err
	}
	// Use the highest applied version, even when the most recent step was
	// filling the gap left by the standalone themes build.
	current, latest, err := provider.GetVersions(ctx)
	if err != nil {
		return err
	}

	// The first themes build used version 20. It later moved to 21 to
	// reserve 20 for document links, which only shipped on the graph branch.
	var themesOnly bool
	if current == documentLinksMigration || current == userThemeMigration {
		err := db.QueryRow(`SELECT
			EXISTS (SELECT 1 FROM pragma_table_info('user') WHERE name = 'theme')
			AND NOT EXISTS (SELECT 1 FROM sqlite_schema WHERE name = 'document_link')
			AND (SELECT count(*) FROM goose_db_version WHERE version_id >= 20) = 1
			AND (SELECT count(DISTINCT version_id) FROM goose_db_version
			     WHERE is_applied AND version_id BETWEEN 1 AND 19) = 19`).Scan(&themesOnly)
		if err != nil {
			return err
		}
	}
	if dbExisted && (current < latest || themesOnly) {
		if err := backupBeforeMigrate(db, dbPath, current, latest); err != nil {
			return err
		}
	}

	if themesOnly {
		if current == documentLinksMigration {
			// Correct the original themes entry without re-adding user.theme.
			if _, err := db.Exec("UPDATE goose_db_version SET version_id = ? WHERE version_id = ?", userThemeMigration, documentLinksMigration); err != nil {
				return fmt.Errorf("identify legacy user theme migration: %w", err)
			}
		}
		// Apply just the known gap. Goose still rejects unrelated missing steps.
		if _, err := provider.ApplyVersion(ctx, documentLinksMigration, true); err != nil {
			return err
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		return err
	}
	if current < documentLinksMigration || themesOnly {
		if err := repos.SyncAllDocumentReferences(db); err != nil {
			return fmt.Errorf("backfill document references: %w", err)
		}
	}
	return nil
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version":
			fmt.Println(version)
			return
		case "backup":
			if err := runBackup(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case "restore":
			if err := runRestore(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case "add-user":
			if err := runAddUser(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		case "token":
			if err := runTokenCLI(os.Args[2:]); err != nil {
				log.Fatal(err)
			}
			return
		}
	}

	backupInterval, err := resolveBackupInterval()
	if err != nil {
		log.Fatalf("invalid AYCORN_BACKUP_INTERVAL: %v", err)
	}

	db, dbPath, err := openAndMigrateDB()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	log.Printf("Using database at %s", dbPath)

	app := newApp(db)
	app.dbPath = dbPath
	app.publicURL = resolvePublicURL()
	app.defaultLocation = resolveDefaultLocation()
	app.mcpAllowedOrigins = resolveMCPAllowedOrigins()

	userCount, err := app.authService.UserCount()
	if err != nil {
		log.Fatal(err)
	}
	if userCount == 0 {
		log.Println("No users yet — run `aycorn add-user` to create an account.")
	}

	trustedProxies, err := parseTrustedProxies(os.Getenv("AYCORN_TRUSTED_PROXIES"))
	if err != nil {
		log.Fatalf("invalid AYCORN_TRUSTED_PROXIES: %v", err)
	}
	app.trustedProxies = trustedProxies

	host := resolveHost()
	ln, port, err := findAvailablePort(host, resolvePort())
	if err != nil {
		log.Fatal(err)
	}

	backupCtx, stopBackups := context.WithCancel(context.Background())
	defer stopBackups()
	backupDone := startBackupScheduler(backupCtx, db, dbPath, backupInterval)
	if backupInterval > 0 {
		log.Printf("Automatic backups scheduled every %s into %s", backupInterval, resolveBackupDir(dbPath))
	} else {
		log.Println("Automatic backups disabled (AYCORN_BACKUP_INTERVAL=0)")
	}

	server := http.Server{
		Handler:           app.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	// Start the server in a goroutine so we can listen for shutdown signals.
	go func() {
		log.Printf("Listening on http://%s", net.JoinHostPort(host, strconv.Itoa(port)))
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	// Block until SIGINT (Ctrl-C) or SIGTERM (kill / make upgrade).
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down — waiting for in-flight requests to finish...")
	stopBackups()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Fatal("Forced shutdown:", err)
	}
	<-backupDone
	log.Println("Done")
}
