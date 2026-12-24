package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestCheckEndsOnceOverPluginsNotApproved: a check of a project whose lock names
// a tool's plugin this machine has not approved ends not ready, once, naming
// each one not approved, a harness's among them, on the line that approves them
// all. With the tools' plugins approved it runs: a harness's plugin that is not
// ends none, nor does one whose bytes are not the lock's, which no approval
// opens.
//
// Risk: a check says one plugin's line after another, or passes over what it
// could not open. Planted: the question left out of the check; the harness's
// plugin and the refused bundle each counted as a tool's.
func TestCheckEndsOnceOverPluginsNotApproved(t *testing.T) {
	t.Parallel()
	const both = ": fixture 1.0.0, zed 1.0.0"
	other := "sha256:" + strings.Repeat("0", 64)
	for name, c := range map[string]struct {
		approved []string
		zed      string
		says     string
	}{
		"none approved":                 {nil, "", both},
		"the harness's approved":        {[]string{"fixture"}, "", ": zed 1.0.0"},
		"the tool's approved":           {[]string{"zed"}, "", ""},
		"both approved":                 {[]string{"fixture", "zed"}, "", ""},
		"a bundle that is not the lock": {[]string{"fixture"}, other, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ships, rows := shippedBoth()
			for i := range rows {
				if rows[i].Name == "zed" && c.zed != "" {
					rows[i].Digest = c.zed
				}
			}
			held, b, _, _ := pinnedWith(t, ships, rows, nil)
			for _, row := range rows {
				for _, name := range c.approved {
					if row.Name == name {
						held.SeedApproval(model.Approval{Digest: model.Digest(row.Digest), Ref: row.Name + "@" + row.Version})
					}
				}
			}
			// the project checked is one that ends green, and the plugins of its
			// folder are those of the lock above
			w, l, ask := releaseWorld(t, testedAt("0.1.0"), "2.5.0", "0.2.0")
			p := w.Ports()
			p.Bundles, p.Trust = b, held.Ports().Trust
			ask.Plugins.Root = "/proj"
			_, err := coreapi.CheckProjectLoaded(t.Context(), p, l, ask)
			if c.says == "" {
				if err != nil {
					t.Fatalf("the check ends on %v, want it run", err)
				}
				return
			}
			un, ok := errors.AsType[*coreapi.UnapprovedLock](err)
			if !ok || !strings.HasSuffix(un.Error(), c.says) {
				t.Fatalf("the check ends on %v, want each plugin not approved, ending %q", err, c.says)
			}
			if next, _ := coreapi.PluginNext(err); next != "gragas plugin approve --from-lock" {
				t.Errorf("the line is %q, want the lock's", next)
			}
		})
	}
}
