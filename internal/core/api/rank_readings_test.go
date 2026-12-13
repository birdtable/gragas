package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheRankingPluginOfAToolIsTheOneThatServesTheTestedVersion: of two plugins of lint-a, tested at
// 2.5.0, the one whose range serves 2.5.0 ranks, at 2.5.0, wherever List puts
// it, and the other is opened, closed and never asked; two that both serve
// 2.5.0 end the read, naming both. The plant is keeping the first in List's
// order, which asks a-lint at the end of its own range.
func TestTheRankingPluginOfAToolIsTheOneThatServesTheTestedVersion(t *testing.T) {
	t.Parallel()
	for _, served := range []string{"<2.0.0", ">=2.0.0 <3.0.0"} {
		w, root := listWorld(t, valueBook())
		a := servedBy(w, root, "a-lint", "1.0.0", "lint-a")
		a.Facts.ToolVersions = served
		var aAsked []plugin.RankRequest
		a.OnRank = func(in plugin.RankRequest) (plugin.RankResponse, error) {
			aAsked = append(aAsked, in)
			return plugin.RankResponse{Words: []plugin.Word{plugin.WordSame}}, nil
		}
		b := servedBy(w, root, "b-lint", "1.0.0", "lint-a")
		b.Facts.ToolVersions = ">=2.0.0 <3.0.0"
		var bAsked []plugin.RankRequest
		b.OnRank = func(in plugin.RankRequest) (plugin.RankResponse, error) {
			bAsked = append(bAsked, in)
			return plugin.RankResponse{Words: []plugin.Word{plugin.WordSame}}, nil
		}
		_, err := coreapi.ListConflicts(context.Background(), w.Ports(), root)
		if served == "<2.0.0" {
			if err != nil || len(aAsked) != 0 || len(bAsked) != 1 || bAsked[0].ToolVersion != "2.5.0" {
				t.Errorf("a-lint serves %s: %v, a asked %+v, b asked %+v; want b alone, at 2.5.0", served, err, aAsked, bAsked)
			}
		} else if err == nil || !strings.Contains(err.Error(), "the plugins a-lint 1.0.0 and b-lint 1.0.0 both serve lint-a 2.5.0") ||
			len(aAsked)+len(bAsked) != 0 {
			t.Errorf("both serve 2.5.0: %v, asked %d and %d; want the read ended, naming both, and neither asked", err, len(aAsked), len(bAsked))
		}
		for name, p := range map[string]interface{ Opened() (int, int) }{"a-lint": a, "b-lint": b} {
			if opened, closed := p.Opened(); opened != 1 || closed != 1 {
				t.Errorf("a-lint serves %s: %s opened %d, closed %d; want once each", served, name, opened, closed)
			}
		}
	}
}
