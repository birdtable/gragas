package coreapi

// What a release is derived from that only coreapi can load (the bundle
// writer's Derivation is pure): the rulebooks a rule map is made toward,
// read as a pinned release is, each held to a digest, and each refusal naming
// what to mend. The release before is read from its folder
// (release_previous.go).

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// towardBooks are the rulebooks the book's rule maps are made toward, each
// read as a pinned release is: held when rulebook.yaml pins it by that name, as
// the parent or as an import, at its version, source and content hash, and
// read through readPinned from the same cache, digest-checked. A map toward a
// rulebook the pins do not name is refused as not held, naming the pin to add.
func towardBooks(ctx context.Context, p port.Ports, rs Releases, b model.Book, cmp release.Compare) ([]release.Toward, error) {
	var out []release.Toward
	var done []string
	for _, m := range b.RuleMaps {
		if slices.Contains(done, m.Toward) {
			continue
		}
		done = append(done, m.Toward)
		pin, ok := pinFor(b, m.Toward)
		if !ok {
			return nil, &lifecycle.Refusal{
				Msg:  fmt.Sprintf("the rule map toward %s is made toward a rulebook that is not held: rulebook.yaml pins no parent or import of that name", m.Toward),
				Hint: "pin " + m.Toward + " in rulebook.yaml, as the parent or as an import, with its version, source and content_hash",
			}
		}
		r, err := readPinned(ctx, p, rs, pin)
		if err != nil {
			return nil, planRefusal(err, pin, rs.Again)
		}
		held := bundleBook(r.doc)
		if held.Identity.Name != m.Toward {
			return nil, &lifecycle.Refusal{
				Msg:  fmt.Sprintf("the release pinned for the rule map toward %s is the rulebook %s", m.Toward, held.Identity.Name),
				Hint: "hold " + pin.field + " to the content hash of " + m.Toward + " " + pin.version,
			}
		}
		out = append(out, release.Toward{Book: held, Compare: cmp})
	}
	return out, nil
}

// pinFor is the pin of the rulebook named name: the parent's, or the first
// import's, false when rulebook.yaml pins none by that name.
func pinFor(b model.Book, name string) (pinned, bool) {
	if pin, ok := parentPin(b); ok && pin.rulebook == name {
		return pin, true
	}
	for _, pin := range importPins(b) {
		if pin.rulebook == name {
			return pin, true
		}
	}
	return pinned{}, false
}
