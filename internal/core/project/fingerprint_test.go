package project

import (
	"strings"
	"testing"
)

// TestAPinsKeyIsTheFormSSHKeygenPrints: want is what ssh-keygen -lf, and so
// ssh.FingerprintSHA256, prints for a real ed25519 key made for this test.
// The pin takes that form and refuses each near miss: no prefix, the prefix
// in lower case, a character short or over, a last character with stray
// bits, padding, and characters that are not base64. Risk: a pin naming a
// key no signature can be checked against, read as if it named one.
func TestAPinsKeyIsTheFormSSHKeygenPrints(t *testing.T) {
	t.Parallel()
	const want = "SHA256:sm4tmRoNJYEI9tUAwd0QZzgxtox92zY4EkZUdxdCiyw"
	if !isFingerprint(want) {
		t.Errorf("isFingerprint(%q) = false", want)
	}
	for _, s := range []string{
		"", "SHA256:", strings.TrimPrefix(want, "SHA256:"), "sha256:" + strings.TrimPrefix(want, "SHA256:"),
		want[:len(want)-1], want + "A", want[:len(want)-1] + "z", want + "=", "SHA256:" + strings.Repeat("!", 43),
	} {
		if isFingerprint(s) {
			t.Errorf("isFingerprint(%q) = true", s)
		}
	}
}
