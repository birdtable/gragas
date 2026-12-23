package coreapi_test

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestOnlyATextPageAndTheManifestReadCRLFAsLF: every other exported file is
// held byte for byte, another .json among them.
// Risk: an export's data file that changed is taken for the one written.
func TestOnlyATextPageAndTheManifestReadCRLFAsLF(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"index.md": "a\n", "index.html": "a\n", coreapi.RenderingManifestFile: "a\n",
		"rows.json": "a\r\n", "a/sidebar.json": "a\r\n", "logo.png": "a\r\n",
	} {
		if got := string(coreapi.AsWritten(name, []byte("a\r\n"))); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}
