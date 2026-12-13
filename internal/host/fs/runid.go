package fs

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// NewRunID answers a run id: sixteen bytes from the cryptographic generator,
// in hex. A run id is not guessable, and a repository test fails on math/rand
// in this package.
func NewRunID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("make a run id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}
