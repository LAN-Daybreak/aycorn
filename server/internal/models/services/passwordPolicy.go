package services

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/scrypt"
)

const (
	MinPasswordLength = 10
	MaxPasswordLength = 200
	MaxEmailLength    = 254

	// scrypt parameters matching Node.js crypto.scrypt defaults (DadBot).
	scryptN       = 16384
	scryptR       = 8
	scryptP       = 1
	scryptKeyLen  = 64
	scryptSaltLen = 16
)

var (
	emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

	commonPasswords = func() map[string]struct{} {
		words := strings.Fields(`123456 123456789 12345678 password qwerty123 qwerty 1234567890 111111 1234567 123123 password1 12345
1q2w3e4r 000000 qwertyuiop 123321 abc123 iloveyou 654321 666666 987654321 123qwe 1qaz2wsx 7777777 123654 112233 121212
dragon monkey letmein football baseball welcome welcome1 sunshine princess master shadow superman michael charlie jordan
trustno1 hello login admin administrator passw0rd p@ssw0rd p@ssword password123 password12 changeme secret starwars
whatever freedom ninja mustang access batman hunter2 zaq12wsx qazwsx asdfghjkl asdfgh zxcvbnm zxcvbnm123 computer
internet samsung google apple iphone nothing qwerty12 qwe123 aa123456 abcd1234 a123456 1q2w3e 1q2w3e4r5t q1w2e3r4
q1w2e3r4t5 asdf1234 test test123 testing guest user default root toor love lovely loveme ilovey0u family flower
summer winter spring autumn hello123 football1 baseball1 soccer hockey golfer fishing hunting cowboys yankees
lakers chelsea liverpool arsenal killer pepper ginger cookie cheese banana orange purple yellow silver golden
diamond tigger buster maggie bailey daisy lucky angel angels jesus god blessed matrix mercedes ferrari porsche
corvette harley chevy ford dadbot daddy dad mom family1 house garage aycorn`)
		set := make(map[string]struct{}, len(words))
		for _, w := range words {
			set[w] = struct{}{}
		}
		return set
	}()
)

// NormalizeEmail trims whitespace, lowercases, and bounds email length for
// consistent storage and lockout keying.
func NormalizeEmail(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > MaxEmailLength {
		s = s[:MaxEmailLength]
	}
	return s
}

// ValidateEmail checks that email has a plausible email format and length.
func ValidateEmail(email string) error {
	trimmed := strings.TrimSpace(email)
	if len(trimmed) == 0 || len(trimmed) > MaxEmailLength || !emailPattern.MatchString(trimmed) {
		return errors.New("that doesn't look like an email address")
	}
	return nil
}

// ValidatePassword enforces DadBot's password policy: at least 10 characters,
// not overly long, not a common password or simple repetition/sequence, not
// derived from the user's email or name, and at least 4 distinct characters.
func ValidatePassword(password, email, name string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return &PasswordPolicyError{
			Message: fmt.Sprintf(`Use at least %d characters; a short phrase works well, like "red barn on maple road".`, MinPasswordLength),
		}
	}
	if len(password) > MaxPasswordLength {
		return &PasswordPolicyError{Message: "That password is too long."}
	}

	lower := strings.ToLower(password)
	core := strings.TrimFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r)
	})

	_, lowerCommon := commonPasswords[lower]
	_, coreCommon := commonPasswords[core]
	if lowerCommon || coreCommon || isAllSameRune(lower) ||
		strings.HasPrefix(lower, "0123456789") ||
		strings.HasPrefix(lower, "1234567890") ||
		strings.HasPrefix(lower, "abcdefghij") {
		return &PasswordPolicyError{Message: "That password is too common; pick something only you would think of."}
	}

	var parts []string
	if normEmail := NormalizeEmail(email); normEmail != "" {
		if utf8.RuneCountInString(normEmail) >= 3 {
			parts = append(parts, normEmail)
			if trimmedEmail := strings.TrimFunc(normEmail, func(r rune) bool {
				return !unicode.IsLetter(r)
			}); trimmedEmail != normEmail && utf8.RuneCountInString(trimmedEmail) >= 3 {
				parts = append(parts, trimmedEmail)
			}
		}
		local := strings.Split(normEmail, "@")[0]
		if utf8.RuneCountInString(local) >= 3 {
			parts = append(parts, local)
		}
	}
	if trimmedName := strings.ToLower(strings.TrimSpace(name)); utf8.RuneCountInString(trimmedName) >= 3 {
		parts = append(parts, trimmedName)
	}
	for _, p := range parts {
		if core == p || lower == p || (strings.Contains(core, p) && len(core)-len(p) < 4) {
			return &PasswordPolicyError{Message: "Don't build the password from the name or email."}
		}
	}

	distinct := make(map[rune]struct{})
	for _, r := range lower {
		distinct[r] = struct{}{}
	}
	if len(distinct) < 4 {
		return &PasswordPolicyError{Message: "Use a few more different characters."}
	}

	return nil
}

func isAllSameRune(s string) bool {
	var first rune
	for i, r := range s {
		if i == 0 {
			first = r
			continue
		}
		if r != first {
			return false
		}
	}
	return len(s) > 0
}

// HashPassword derives a 64-byte scrypt key with a fresh 16-byte random salt
// using parameters equivalent to Node.js's default crypto.scrypt (N=16384, r=8, p=1).
func HashPassword(password string) (string, error) {
	if len(password) > MaxPasswordLength {
		return "", &PasswordPolicyError{Message: "That password is too long."}
	}
	salt := make([]byte, scryptSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	hash, err := scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, scryptKeyLen)
	if err != nil {
		return "", fmt.Errorf("scrypt hash: %w", err)
	}
	return fmt.Sprintf("scrypt$%s$%s",
		base64.StdEncoding.EncodeToString(salt),
		base64.StdEncoding.EncodeToString(hash),
	), nil
}

// VerifyPassword checks password against a stored "scrypt$<salt>$<hash>" string
// using constant-time comparison.
func VerifyPassword(password, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 3 || parts[0] != "scrypt" {
		return false
	}
	salt, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil || len(salt) == 0 {
		return false
	}
	expected, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil || len(expected) != scryptKeyLen {
		return false
	}
	actual, err := scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
