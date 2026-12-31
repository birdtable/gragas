package coreapi_test

import (
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestALaterRulebookWhoseBaseIsNotInItIsSaid: of a project of several
// rulebooks, a later one that names a base its layers do not hold writes no
// file for agents, and check and status say its base was not judged. With the
// layer there, nothing refuses and no row stands.
//
// Risk: the first rulebook's base answers for every other, and a project is
// served a part of its rules.
func TestALaterRulebookWhoseBaseIsNotInItIsSaid(t *testing.T) {
	t.Parallel()
	const unjudged = "the rules of the base under-second were not judged"
	at := model.Base{Name: "under-second", Version: "1.0.0", Source: "https://example.invalid/under", Fingerprint: model.Digest("t2:" + strings.Repeat("a", 64))}
	for name, layers := range map[string][]model.Base{"no layer": nil, "the layer there": {at}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveralOf(t, func(_ int, tree map[string]string) map[string]string {
				shipsHarness(tree)
				return tree
			}, func(b *model.Book) { b.Identity.Base, b.Identity.Bases = &at, layers })
			held := layers != nil

			s.installs(t, "1.0.0", listWasm())
			in := coreapi.AgentsIn(t.Context(), s.served(), s.root, []string{"fixture"}, manifested(s.w))
			done := in(coreapi.Lines{Command: "gragas init --agents fixture", Applies: "gragas init --agents fixture --apply", Who: testWho}, "opt-in", "v0.0.0-test").Apply(t.Context(), "")
			said := fmt.Sprintf("%s %v", said(done.Refusal), done.Cause)
			if (done.Word == model.Done) != held || !held && !strings.Contains(said, "takes rules from under-second") {
				t.Errorf("the opt-in ends %s: %s", done.Word, said)
			}
			if written := len(s.lock(t).Written); (written > 0) != held {
				t.Errorf("%d files for agents are written", written)
			}

			got, err := coreapi.CheckProjectAt(t.Context(), s.served(), string(s.root), ".gragas/pin.json", manifested(s.w))
			if err != nil {
				t.Fatal(err)
			}
			if rows := fmt.Sprintf("%+v", got.NotChecked); strings.Contains(rows, unjudged) == held {
				t.Errorf("check says %s", rows)
			}
			p := s.served()
			status, err := coreapi.StatusAt(t.Context(), p, string(s.root), ".gragas/pin.json", coreapi.StatusAsk{Engine: "v1.0.0", Files: manifested(s.w).Files, Releases: manifested(s.w).Releases, Contracts: p.Schema})
			if err != nil {
				t.Fatal(err)
			}
			if rows := strings.Join(status.NotChecked, "\n"); strings.Contains(rows, unjudged) == held {
				t.Errorf("status says %s", rows)
			}
		})
	}
}
