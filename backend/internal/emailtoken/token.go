// Package emailtoken issues single purpose tokens for actions taken from an
// email without signing in (turning the weekly prompt off, undoing that, and
// resuming after an auto pause). Only a SHA-256 hash of a token is stored.
// A token never grants a session and never reveals the account's email.
package emailtoken

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"
)

// PurposeWeeklyPrompt is the only purpose so far. The database CHECK on
// email_action_tokens.purpose lists the same values.
const PurposeWeeklyPrompt = "weekly_prompt"

// Lifetime is how long an emailed link keeps working.
const Lifetime = 180 * 24 * time.Hour

// tokenBytes gives 256 bits of entropy, which base64url encodes as exactly
// tokenLen characters with no padding.
const (
	tokenBytes = 32
	tokenLen   = 43
)

// Generate returns a new URL safe token and the hash to store.
func Generate() (string, []byte, error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("generating email action token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	return token, Hash(token), nil
}

// Hash hashes the token exactly as it appears in the URL. There is no decode
// step, so a malformed token cannot behave differently from an unknown one.
func Hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// WellFormed reports whether token has the shape Generate produces. Callers
// check it before touching the database and treat a failure exactly like an
// unknown token.
func WellFormed(token string) bool {
	if len(token) != tokenLen {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_':
		default:
			return false
		}
	}
	return true
}
