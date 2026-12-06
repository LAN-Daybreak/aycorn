package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

// runTokenCLI handles `aycorn token <create|list|revoke>`.
func runTokenCLI(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: aycorn token <create|list|revoke> [options]")
	}

	db, _, err := openAndMigrateDB()
	if err != nil {
		return err
	}
	defer db.Close()

	authRepo := &repos.AuthRepo{DB: db}
	tokenService := services.NewTokenService(&repos.TokenRepo{DB: db}, authRepo)

	return dispatchTokenCLI(args, os.Stdout, authRepo, tokenService)
}

func dispatchTokenCLI(args []string, out io.Writer, authRepo *repos.AuthRepo, tokenService *services.TokenService) error {
	switch args[0] {
	case "create":
		fs := flag.NewFlagSet("token create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		email := fs.String("email", "", "Account email (optional if only one user exists)")
		name := fs.String("name", "", "Token name (e.g. \"Claude Code\")")
		expiresDays := fs.Int("expires-days", 0, "Optional expiration in days (0 = never expires)")
		if err := fs.Parse(args[1:]); err != nil {
			return fmt.Errorf("usage: aycorn token create --name <name> [--email <email>] [--expires-days <n>]: %w", err)
		}
		if strings.TrimSpace(*name) == "" {
			return errors.New("usage: aycorn token create --name <name> [--email <email>] [--expires-days <n>]")
		}

		user, err := resolveTokenCLIUser(authRepo, *email)
		if err != nil {
			return err
		}

		if *expiresDays < 0 {
			return errors.New("--expires-days must be 0 (never expires) or a positive number of days")
		}
		var exp *int
		if *expiresDays > 0 {
			d := *expiresDays
			exp = &d
		}
		created, err := tokenService.CreateToken(user.ID, *name, exp)
		if err != nil {
			return err
		}

		fmt.Fprintf(out, "Created API token #%d (%s) for %s.\n", created.ID, created.Name, user.Email)
		fmt.Fprintf(out, "Token (shown once — copy it now):\n%s\n", created.Token)
		return nil

	case "list":
		fs := flag.NewFlagSet("token list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		email := fs.String("email", "", "Filter by account email")
		if err := fs.Parse(args[1:]); err != nil {
			return fmt.Errorf("usage: aycorn token list [--email <email>]: %w", err)
		}

		var tokens []models.APIToken
		if strings.TrimSpace(*email) != "" {
			user, err := authRepo.FindUserByEmail(services.NormalizeEmail(*email))
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("no user found with email %q", *email)
			}
			if err != nil {
				return err
			}
			tokens, err = tokenService.ListTokens(user.ID)
			if err != nil {
				return err
			}
		} else {
			var err error
			tokens, err = tokenService.ListAllTokens()
			if err != nil {
				return err
			}
		}

		if len(tokens) == 0 {
			fmt.Fprintln(out, "No API tokens.")
			return nil
		}
		for _, t := range tokens {
			created := time.UnixMilli(t.CreatedAt).UTC().Format("2006-01-02")
			exp := "never"
			if t.ExpiresAt != nil {
				exp = time.UnixMilli(*t.ExpiresAt).UTC().Format("2006-01-02")
			}
			lastUsed := "never"
			if t.LastUsedAt != nil {
				lastUsed = time.UnixMilli(*t.LastUsedAt).UTC().Format("2006-01-02")
			}
			fmt.Fprintf(out, "#%d  %-24s  %s...  created:%s  last_used:%s  expires:%s\n",
				t.ID, t.Name, t.TokenPrefix, created, lastUsed, exp)
		}
		return nil

	case "revoke":
		if len(args) != 2 {
			return errors.New("usage: aycorn token revoke <id>")
		}
		id, err := strconv.Atoi(args[1])
		if err != nil || id <= 0 {
			return fmt.Errorf("invalid token id %q", args[1])
		}
		if err := tokenService.RevokeTokenByID(id); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("token #%d not found", id)
			}
			return err
		}
		fmt.Fprintf(out, "Revoked token #%d.\n", id)
		return nil

	default:
		return fmt.Errorf("unknown token subcommand %q (expected create, list, or revoke)", args[0])
	}
}

func resolveTokenCLIUser(authRepo *repos.AuthRepo, rawEmail string) (*models.User, error) {
	if strings.TrimSpace(rawEmail) != "" {
		u, err := authRepo.FindUserByEmail(services.NormalizeEmail(rawEmail))
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("no user found with email %q", rawEmail)
		}
		return u, err
	}
	users, err := authRepo.ListUsers()
	if err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, errors.New("no users exist yet — run `aycorn add-user` first")
	}
	if len(users) > 1 {
		return nil, errors.New("multiple users exist — specify --email <email>")
	}
	return &users[0], nil
}
