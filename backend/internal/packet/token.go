package packet

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
)

// tokenBytes is the entropy of a share token: 256 bits, well above the 128 bit
// minimum in the contract.
const tokenBytes = 32

// generateToken returns a URL safe, unpadded base64 token and its SHA-256 hash.
// Only the hash is ever stored.
func generateToken() (string, []byte, error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", nil, fmt.Errorf("generating share token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	return token, hashToken(token), nil
}

// hashToken hashes the token exactly as it appears in the URL. There is no
// decode step, so a malformed token follows the same path as a valid one.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func shareURL(frontendURL, token string) string {
	return strings.TrimRight(frontendURL, "/") + "/shared/" + token
}

func linkStatus(l Link, now time.Time) string {
	switch {
	case l.RevokedAt != nil:
		return LinkRevoked
	case !l.ExpiresAt.After(now):
		return LinkExpired
	default:
		return LinkActive
	}
}

func toLinkResponse(l Link, now time.Time) LinkResponse {
	return LinkResponse{
		ID:            l.ID,
		Label:         l.Label,
		CreatedAt:     l.CreatedAt.UTC(),
		ExpiresAt:     l.ExpiresAt.UTC(),
		RevokedAt:     utcPtr(l.RevokedAt),
		FirstOpenedAt: utcPtr(l.FirstOpenedAt),
		LastOpenedAt:  utcPtr(l.LastOpenedAt),
		OpenCount:     l.OpenCount,
		Status:        linkStatus(l, now),
	}
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
