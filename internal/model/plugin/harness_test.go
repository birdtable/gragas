package plugin_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAHarnessHasItsHookAndPatternTogetherOrNeither: the decoder takes a
// one-file harness and a full one, and refuses half of the pair by name.
func TestAHarnessHasItsHookAndPatternTogetherOrNeither(t *testing.T) {
	t.Parallel()
	const pattern = `,"file_pattern":{"field":"paths","form":"list"}`
	const hook = `,"hook":{"argv":["gragas"],"event":"BeforeEdit","file":"s.json","matcher":"Edit"}`
	for _, tc := range []struct{ name, more, refused string }{
		{"neither", "", ""},
		{"both", pattern + hook, ""},
		{"a hook alone", hook, "has a hook and no member file_pattern"},
		{"a pattern alone", pattern, "has a file_pattern and no member hook"},
	} {
		v, err := canon.Decode([]byte(`{"folder":".harness","index":"rules.md"` + tc.more + `}`))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		var h plugin.HarnessSpec
		err = h.FromCanon(v)
		if tc.refused == "" && err != nil || tc.refused != "" && (err == nil || !strings.Contains(err.Error(), tc.refused)) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.refused)
		}
	}
}
