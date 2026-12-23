package model_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheStartOfADigest: a digest in form is named by its algorithm and twelve
// digits, the empty one by nothing, and any other text by the same words, with
// no part of it.
//
// Risk: a part of a text a file holds is taken for a digest and said.
func TestTheStartOfADigest(t *testing.T) {
	t.Parallel()
	hex := strings.Repeat("0123456789abcdef", 4)
	for name, tc := range map[string]struct {
		digest model.Digest
		want   string
	}{
		"a digest":        {model.Digest("sha256:" + hex), "sha256:0123456789ab"},
		"none":            {"", ""},
		"no colon":        {model.Digest(hex), "(not a digest)"},
		"a digit short":   {model.Digest("sha256:" + hex[1:]), "(not a digest)"},
		"a digit more":    {model.Digest("sha256:" + hex + "0"), "(not a digest)"},
		"capital letters": {model.Digest("sha256:" + strings.ToUpper(hex)), "(not a digest)"},
		"a word inside":   {model.Digest("sha256:" + hex[:20] + "zorbquux" + hex[28:]), "(not a digest)"},
		"an address":      {"https://ann:zq12pw@h.test", "(not a digest)"},
	} {
		if got := tc.digest.Start(); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
