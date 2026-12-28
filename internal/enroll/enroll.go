// Package enroll issues and verifies client enrollment tokens.
package enroll

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// NewToken creates a fresh enrollment token; the returned hash is what the
// server stores.
func NewToken() (token string, hash []byte, err error) {
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return "", nil, err
	}
	token = "rh-" + base64.RawURLEncoding.EncodeToString(raw)
	return token, Hash(token), nil
}

// Hash derives the stored form of a token. Comparison against the stored
// digest happens over the raw bytes (LookupToken matches on equality of
// the sha256 digest).
func Hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// HashHex is the hex form of Hash — what a token looks like when rendered
// from storage for inspection.
func HashHex(token string) string {
	return hex.EncodeToString(Hash(token))
}
