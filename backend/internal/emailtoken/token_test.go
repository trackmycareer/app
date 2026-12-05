package emailtoken

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"
)

func TestGenerate(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 50; i++ {
		token, hash, err := Generate()
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}
		if !WellFormed(token) {
			t.Fatalf("generated token %q is not well formed", token)
		}
		if !bytes.Equal(hash, Hash(token)) {
			t.Fatal("returned hash does not match Hash(token)")
		}
		if seen[token] {
			t.Fatal("duplicate token")
		}
		seen[token] = true
	}
}

func TestHashIsSHA256OfURLForm(t *testing.T) {
	const token = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQ"
	want := sha256.Sum256([]byte(token))
	if !bytes.Equal(Hash(token), want[:]) {
		t.Fatal("Hash must be SHA-256 of the token as it appears in the URL")
	}
}

func TestWellFormed(t *testing.T) {
	valid := strings.Repeat("a", 43)
	tests := []struct {
		name  string
		token string
		want  bool
	}{
		{"valid letters", valid, true},
		{"valid url alphabet", "Az09-_" + strings.Repeat("x", 37), true},
		{"empty", "", false},
		{"one short", valid[:42], false},
		{"one long", valid + "a", false},
		{"padding character", strings.Repeat("a", 42) + "=", false},
		{"standard base64 plus", strings.Repeat("a", 42) + "+", false},
		{"slash", strings.Repeat("a", 42) + "/", false},
		{"dot", strings.Repeat("a", 42) + ".", false},
		{"percent encoded", strings.Repeat("a", 40) + "%2F", false},
		{"multibyte rune", strings.Repeat("a", 41) + "é", false},
		{"space", strings.Repeat("a", 42) + " ", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WellFormed(tt.token); got != tt.want {
				t.Errorf("WellFormed(%q) = %v, want %v", tt.token, got, tt.want)
			}
		})
	}
}
