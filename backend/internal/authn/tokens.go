// Package authn authenticates requests, owns server-side sessions and the
// credential mechanisms: the OpenID Connect provider and the break-glass local
// login.
package authn

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

// tokenBytes is the entropy carried by every opaque token the package issues.
const tokenBytes = 32

// NewToken returns a fresh opaque token and the hash that must be stored in the
// database. The plaintext is only ever sent to the client, never persisted.
func NewToken() (plaintext string, hash string, err error) {
	buffer := make([]byte, tokenBytes)
	if _, err = io.ReadFull(rand.Reader, buffer); err != nil {
		return "", "", fmt.Errorf("generating a random token: %w", err)
	}

	plaintext = base64.RawURLEncoding.EncodeToString(buffer)
	return plaintext, HashToken(plaintext), nil
}

// HashToken returns the hexadecimal SHA-256 digest of a token. Digesting keeps
// the database from holding anything that could be replayed if it leaked.
func HashToken(plaintext string) string {
	digest := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(digest[:])
}

// recoveryCodeAlphabet is a Crockford base32 alphabet: thirty-two symbols with
// the letters and digits that are easy to confuse left out. Thirty-two symbols
// divide a byte evenly, so mapping a random byte onto one introduces no bias.
const recoveryCodeAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// recoveryCodeLength is the number of symbols in a recovery code, which carries
// eighty bits of entropy once grouped.
const recoveryCodeLength = 16

// recoveryCodeGroup is how many symbols sit between the separators a reader
// copies along with.
const recoveryCodeGroup = 4

// NewRecoveryCode returns a recovery code a guest can carry to another device,
// together with the hash that must be stored. The code is grouped in fours so it
// can be read aloud or typed without mistake.
func NewRecoveryCode() (plaintext string, hash string, err error) {
	buffer := make([]byte, recoveryCodeLength)
	if _, err = io.ReadFull(rand.Reader, buffer); err != nil {
		return "", "", fmt.Errorf("generating a recovery code: %w", err)
	}

	var builder strings.Builder
	builder.Grow(len(buffer) + len(buffer)/recoveryCodeGroup)
	for index := 0; index < len(buffer); index++ {
		if index > 0 && index%recoveryCodeGroup == 0 {
			builder.WriteByte('-')
		}
		builder.WriteByte(recoveryCodeAlphabet[int(buffer[index])%len(recoveryCodeAlphabet)])
	}

	plaintext = builder.String()
	return plaintext, HashToken(plaintext), nil
}

// NormalizeRecoveryCode reduces a code typed by hand to the grouped form that is
// hashed, so spacing, case and stray punctuation do not matter.
func NormalizeRecoveryCode(input string) string {
	trimmed := strings.ToUpper(strings.TrimSpace(input))

	var kept strings.Builder
	kept.Grow(len(trimmed) + len(trimmed)/recoveryCodeGroup)
	written := 0
	for _, symbol := range trimmed {
		if !strings.ContainsRune(recoveryCodeAlphabet, symbol) {
			continue
		}
		if written > 0 && written%recoveryCodeGroup == 0 {
			kept.WriteByte('-')
		}
		kept.WriteRune(symbol)
		written++
	}
	return kept.String()
}

// TokensMatch compares two secrets without leaking their content through
// timing. It returns false when either side is empty.
func TokensMatch(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
