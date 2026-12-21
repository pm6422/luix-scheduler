package engine

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// GenerateCallbackToken creates a URL-safe 256-bit random token for ASYNC_CALLBACK runs.
func GenerateCallbackToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashCallbackToken computes lowercase hex SHA-256 of the trimmed token.
func HashCallbackToken(token string) string {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(trimmed))
	return hex.EncodeToString(sum[:])
}

// MatchCallbackToken verifies rawToken against expectedHash in constant time.
func MatchCallbackToken(rawToken, expectedHash string) bool {
	if strings.TrimSpace(rawToken) == "" || strings.TrimSpace(expectedHash) == "" {
		return false
	}
	computed := HashCallbackToken(rawToken)
	return subtle.ConstantTimeCompare([]byte(computed), []byte(expectedHash)) == 1
}
