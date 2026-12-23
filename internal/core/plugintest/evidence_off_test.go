package plugintest

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnEntryBoundOffHoldsReadBackOffOrAbsentAndIsRedReadBackOn: the
// readback of an entry the preset binds off holds when the plugin writes it
// off or leaves it out, and is red when it writes it on. Risk: a plugin that
// honours off goes red, and one that ignores off and writes the entry on
// passes.
func TestAnEntryBoundOffHoldsReadBackOffOrAbsentAndIsRedReadBackOn(t *testing.T) {
	t.Parallel()
	off := true
	want := []plugin.PresetEntry{{Key: "wrap", Target: "source", Off: &off}}
	rb := readbackRule{severity: true}
	for name, got := range map[string][]plugin.Entry{
		"absent":        nil,
		"read back off": {{Key: "wrap", On: false}},
	} {
		if what, _ := diff("c", "source", want, got, nil, rb, false); len(what) != 0 {
			t.Errorf("%s: %v, want it to hold", name, what)
		}
	}
	what, _ := diff("c", "source", want, []plugin.Entry{{Key: "wrap", On: true}}, nil, rb, false)
	if len(what) != 1 || !strings.Contains(what[0], "bound off in the preset and read back on") {
		t.Errorf("read back on: %v, want it red", what)
	}
}
