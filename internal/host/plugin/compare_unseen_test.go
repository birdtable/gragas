package plugin

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAComparesUnseenIsRefusedOfAPluginThatDoesNotNeedIt: the host's own
// Compare hands on an unseen answer of a plugin that needs compare-unseen and
// refuses it of one that does not. Planted: Compare handing on what was decoded.
func TestAComparesUnseenIsRefusedOfAPluginThatDoesNotNeedIt(t *testing.T) {
	t.Parallel()
	for name, needs := range map[string]string{"needs compare-unseen": `["compare-unseen"]`, "needs nothing": `[]`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			manifest := manifestOf(t, echo().bytes(), `"needs": []`, `"needs": `+needs, `["plan", "entries"]`, `["plan", "entries", "compare"]`)
			r := newRigOf(t, manifest, echo().bytes(), []string{plugin.FeatureCompareUnseen})
			r.codec.compared = plugin.CompareResponse{Unseen: []plugin.Unread{{File: "a.json", Why: "a part from a package"}}}
			p, err := r.open(t)
			if err != nil {
				t.Fatal(err)
			}
			got, err := p.Compare(t.Context(), plugin.CompareRequest{})
			if needs != `[]` {
				if err != nil || len(got.Unseen) != 1 {
					t.Errorf("%+v, %v; want the answer with its unseen", got, err)
				}
				return
			}
			refused, ok := errors.AsType[*plugin.AnswerError](err)
			if !ok || refused.Path != "/ok/unseen" || len(got.Unseen) != 0 {
				t.Errorf("%+v, %v; want the whole answer refused at /ok/unseen", got, err)
			}
		})
	}
}
