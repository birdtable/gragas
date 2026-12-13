package release

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheFixedTestedSetIsTheProposalWithTheIdentitysPluginsAndKits: the
// proposal's tools, adapters and engine replace the claim's, the claim's
// plugins and kits stay, no proposal keeps the claim, and neither argument is
// changed. Risk: the yes drops the plugins the presets are chosen by, or
// keeps a tool version no cell ran.
func TestTheFixedTestedSetIsTheProposalWithTheIdentitysPluginsAndKits(t *testing.T) {
	t.Parallel()
	claimed := &model.Tested{
		Tools:     []model.Version{{Name: "golangci-lint", Version: "2.1.0"}},
		Plugins:   []model.Version{{Name: "wrapcheck-plugin", Version: "1.4.0"}},
		Kits:      []model.Version{{Name: "fixture-kit", Version: "0.2.0"}},
		Adapters:  []model.Version{{Name: "golangci-lint", Version: "1.0.0"}},
		MinEngine: "0.1.0",
	}
	proposed := &model.Tested{
		Tools:     []model.Version{{Name: "golangci-lint", Version: "2.2.0"}},
		Adapters:  []model.Version{{Name: "golangci-lint", Version: "1.1.0"}},
		MinEngine: "0.2.0",
	}
	was, wasProposed := *claimed, *proposed
	got := FixedTested(claimed, proposed)
	want := &model.Tested{Tools: proposed.Tools, Plugins: claimed.Plugins, Kits: claimed.Kits, Adapters: proposed.Adapters, MinEngine: "0.2.0"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FixedTested = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(*claimed, was) || !reflect.DeepEqual(*proposed, wasProposed) {
		t.Error("FixedTested changed an argument")
	}
	if got := FixedTested(claimed, nil); got != claimed {
		t.Errorf("with no proposal, FixedTested = %+v, want the claim", got)
	}
	if got := FixedTested(nil, proposed); !reflect.DeepEqual(got, &model.Tested{Tools: proposed.Tools, Adapters: proposed.Adapters, MinEngine: "0.2.0"}) {
		t.Errorf("with no claim, FixedTested = %+v, want the proposal", got)
	}
}
