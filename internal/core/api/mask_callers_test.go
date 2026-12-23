package coreapi

// The names list over what leaves by ways of its own.

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestEveryWayOutHidesANameAnAnchoredLineHolds: an exported page, a fetch's
// words and a --json value say no name that an anchored line of the list holds:
// inside a sentence, percent-encoded, or with a sign one cannot see inside it.
func TestEveryWayOutHidesANameAnAnchoredLineHolds(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("^zorbquux$\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{
		"ask zorbquux first", "a 5%zorbquux", "see x%2Fzorbquux", "see x%20zorbquux", "see zorb%71uux",
		"ask zorb\u200bquux first", "ask zorb\u00adquux first",
	} {
		pages, err := maskedFiles([]model.File{{Path: "page.md", Data: []byte(text)}}, names)
		if err != nil {
			t.Fatal(err)
		}
		m := documentMask{mask: names.Mask, kind: "Result"}
		doc, _, err := m.hide([]byte(`{"msg":"` + text + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		for way, said := range map[string]string{
			"an exported page": string(pages[0].Data), "a fetch's words": memberSaid(names, text), "a --json value": string(doc),
		} {
			// fetch hides the whole of a text that may hold a login
			if !strings.Contains(said, "name") && !strings.Contains(said, "not shown") || strings.Contains(said, "zorb") {
				t.Errorf("%s of %q: %q", way, text, said)
			}
		}
	}
}
