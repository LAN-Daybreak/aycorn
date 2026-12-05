package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	"golang.org/x/term"
)

// runAddUser handles `aycorn add-user`: interactive account creation.
// Passwords are never accepted via flags, arguments, or environment variables.
func runAddUser(args []string) error {
	if len(args) > 0 {
		return errors.New("usage: aycorn add-user (interactive only; flags and arguments are not accepted)")
	}

	db, _, err := openAndMigrateDB()
	if err != nil {
		return err
	}
	defer db.Close()

	authService := services.NewAuthService(&repos.AuthRepo{DB: db})

	reader := bufio.NewReader(os.Stdin)
	fd := int(os.Stdin.Fd())
	isTTY := term.IsTerminal(fd)

	readSecret := func(prompt string) (string, error) {
		fmt.Fprint(os.Stdout, prompt)
		if isTTY {
			raw, err := term.ReadPassword(fd)
			fmt.Fprintln(os.Stdout)
			if err != nil {
				return "", err
			}
			return string(raw), nil
		}
		line, err := readLine(reader)
		if err != nil {
			return "", err
		}
		fmt.Fprintln(os.Stdout)
		return line, nil
	}

	return runAddUserInteractive(reader, os.Stdout, readSecret, authService)
}

func readLine(r *bufio.Reader) (string, error) {
	line, err := r.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || line == "") {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func runAddUserInteractive(
	in *bufio.Reader,
	out io.Writer,
	readSecret func(prompt string) (string, error),
	authService *services.AuthService,
) error {
	fmt.Fprint(out, "Email: ")
	rawEmail, err := readLine(in)
	if err != nil {
		return fmt.Errorf("read email: %w", err)
	}
	email := services.NormalizeEmail(rawEmail)
	if err := services.ValidateEmail(email); err != nil {
		return err
	}

	exists, err := authService.UserExistsByEmail(email)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("an account with email %q already exists", email)
	}

	defaultName := strings.Split(email, "@")[0]
	fmt.Fprintf(out, "Name [%s]: ", defaultName)
	rawName, err := readLine(in)
	if err != nil {
		return fmt.Errorf("read name: %w", err)
	}
	name := strings.TrimSpace(rawName)
	if name == "" {
		name = defaultName
	}

	password, err := readSecret("Password (10+ characters): ")
	if err != nil {
		return fmt.Errorf("read password: %w", err)
	}
	if err := services.ValidatePassword(password, email, name); err != nil {
		return err
	}

	confirm, err := readSecret("Confirm password: ")
	if err != nil {
		return fmt.Errorf("read password confirmation: %w", err)
	}
	if confirm != password {
		return errors.New("passwords did not match")
	}

	user, err := authService.CreateUser(email, name, password)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Created user %q (%s).\n", user.Email, user.Name)
	return nil
}
