package models

import "strings"

const DefaultTheme = "default"

// validThemes is the server-side allowlist of user-selectable color themes.
// Adding a new theme only requires registering its ID here and in the frontend
// theme registry — no database migration is needed.
var validThemes = map[string]struct{}{
	DefaultTheme:        {},
	"kiln":              {},
	"lamplight-atelier": {},
	"mulberry-paper":    {},
	"lumen-slate":       {},
}

// NormalizeTheme trims whitespace and lowercases a theme identifier.
// An empty value normalizes to DefaultTheme.
func NormalizeTheme(theme string) string {
	t := strings.ToLower(strings.TrimSpace(theme))
	if t == "" {
		return DefaultTheme
	}
	return t
}

// IsValidTheme reports whether theme is a registered user theme identifier.
func IsValidTheme(theme string) bool {
	_, ok := validThemes[theme]
	return ok
}
