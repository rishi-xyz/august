// Package token makes the random secrets August sends to people (session,
// sign-in and invite tokens). Only their SHA-256 hash is ever stored.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

// New returns a random 256-bit token (base64url, 43 characters) and its hash.
func New() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never returns an error
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, Hash(t)
}

// Hash is the form in which a token is stored and looked up.
func Hash(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}
