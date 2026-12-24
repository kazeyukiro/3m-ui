// Package sudokukey implements the X25519 key and credential encoding used by
// Sudoku v2 (tsudoku), matching MetaCubeX/mihomo's
// transport/sudoku/tsudoku/session/keys.go.
package sudokukey

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
)

var b64 = base64.RawURLEncoding

var errKey = errors.New("sudoku: malformed key")

// GenerateKey returns a fresh X25519 private key and its public key, both in
// unpadded base64url.
func GenerateKey() (priv, pub string, err error) {
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return b64.EncodeToString(k.Bytes()), b64.EncodeToString(k.PublicKey().Bytes()), nil
}

// PublicKey derives the base64url public key from a base64url X25519 private key.
func PublicKey(priv string) (string, error) {
	k, err := parsePrivate(priv)
	if err != nil {
		return "", err
	}
	return b64.EncodeToString(k.PublicKey().Bytes()), nil
}

// Credential computes the server-side credential for a user's private key:
// base64url(uid || public key), where uid is the first 8 bytes of
// SHA-256(private key bytes). This mirrors session.Credential upstream.
func Credential(priv string) (string, error) {
	k, err := parsePrivate(priv)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(k.Bytes())
	out := make([]byte, 0, 40)
	out = append(out, h[:8]...)
	out = append(out, k.PublicKey().Bytes()...)
	return b64.EncodeToString(out), nil
}

// IsPrivateKey reports whether s is a 32-byte unpadded base64url X25519 private key.
func IsPrivateKey(s string) bool {
	_, err := parsePrivate(s)
	return err == nil
}

// IsCredential reports whether s is a 40-byte unpadded base64url user credential.
func IsCredential(s string) bool {
	b, err := b64.DecodeString(s)
	return err == nil && len(b) == 40
}

func parsePrivate(s string) (*ecdh.PrivateKey, error) {
	b, err := b64.DecodeString(s)
	if err != nil || len(b) != 32 {
		return nil, errKey
	}
	return ecdh.X25519().NewPrivateKey(b)
}
