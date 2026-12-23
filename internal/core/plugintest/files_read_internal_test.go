package plugintest

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAPluginThatSaysWhatWasReadShowsAFileLeftOut asks C19 of a plugin with
// files-read for one case whose read leaves a fixture out.
func TestAPluginThatSaysWhatWasReadShowsAFileLeftOut(t *testing.T) {
	t.Parallel()
	req := &plugin.FindingsRequest{Fixtures: []string{"a.src", "b.src"}}
	const want = "no findings case where read leaves out a fixture the tool passed over"
	for _, c := range []struct {
		name  string
		says  bool
		read  []string
		asked bool
	}{
		{"every file read", true, []string{"a.src", "b.src"}, true},
		{"one left out", true, []string{"a.src"}, false},
		{"none read", true, []string{}, false},
		{"no feature", false, nil, false},
	} {
		answer := plugin.FindingsResponse{Ran: true, Findings: []plugin.Finding{}, Read: c.read}
		ok, _ := answer.ToCanon().(canon.Object)
		got := findings([]kase{{name: "1-findings", req: req, resp: plugin.Response{Ok: ok}}}, c.says)
		if slices.Contains(got, want) != c.asked {
			t.Errorf("%s: %q, want the line said %t", c.name, got, c.asked)
		}
	}
}
