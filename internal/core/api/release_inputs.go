package coreapi

// What a release is derived from that only coreapi can load (the bundle
// writer's Derivation is pure): the rulebooks a rule map is made toward,
// read as a pinned release is, each held to a digest, and each refusal naming
// what to mend. The release before is read from its folder
// (release_previous.go).

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// towardBooks are the rulebooks the book's rule maps are made toward, each
// read from the release its map names: at its version, source and
// fingerprint, through the same cache, digest-checked. Nothing of it comes
// into the book: it is read for the marks and the ids alone.
func towardBooks(ctx context.Context, p port.Ports, rs Releases, b model.Book, cmp release.Compare) ([]release.Toward, error) {
	var out []release.Toward
	for _, m := range b.RuleMaps {
		pin := mapPin(m, rs.Say)
		r, err := readSaid(ctx, p, rs, pin)
		if err != nil {
			return nil, planRefusal(err, pin, rs.Again)
		}
		held := r.whole.Unshown()
		if held.Identity.Name != m.Toward {
			return nil, &release.Refusal{
				Msg:  fmt.Sprintf("the release pinned for the rule map toward %s is the rulebook %s", m.Toward, held.Identity.Name),
				Hint: "hold " + pin.field + " to the fingerprint of " + m.Toward + " " + pin.version, Advice: true,
			}
		}
		out = append(out, release.Toward{Book: held, Compare: cmp})
	}
	return out, nil
}

// mapPin is the pin of the release the rule map m is made toward.
func mapPin(m model.RuleMapDecl, say func(string) string) pinned {
	return pinned{role: "mapped rulebook", rulebook: m.Toward, version: m.Version, source: m.Source, say: say, hash: string(m.Fingerprint),
		field: release.RuleMapDir + "/" + m.Toward + ".json: fingerprint"}
}
