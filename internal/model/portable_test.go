package model_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestOnlyAPortableSourceIsOne: an https or ssh address with nothing secret is
// portable, and a path on a machine is not. Risk: a release that carries
// somebody's folder or token.
func TestOnlyAPortableSourceIsOne(t *testing.T) {
	t.Parallel()
	if model.PortableSource("") {
		t.Error("PortableSource of no source = true, want false")
	}
	for source, want := range map[string]bool{
		"https://example.com/book.git":      true,
		"ssh://git@example.com/book.git":    true,
		"../book.git":                       false,
		"books/book.git":                    false,
		"file:///books/book.git":            false,
		"https://user@example.com/b.git":    false,
		"ssh://git:pw@example.com/b.git":    false,
		"https://example.com/b.git?token=1": false,
		"https:///b.git":                    false,
	} {
		if got := model.PortableSource(source); got != want {
			t.Errorf("PortableSource(%q) = %v, want %v", source, got, want)
		}
	}
}
