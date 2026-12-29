package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARecordingInAProjectEndsOnTheApprovalOfItsLock: a recording whose plugin is
// one of a pinned release ends on the error that names each plugin of the lock
// not approved, and so on the one line that approves them all.
//
// Risk: a sentence that names every plugin, over the line of one. Planted: that
// error taken for the refusal of the one plugin.
func TestARecordingInAProjectEndsOnTheApprovalOfItsLock(t *testing.T) {
	t.Parallel()
	w, root := recordWorld(t, nil)
	un := &coreapi.UnapprovedLock{Plugins: []model.PluginRef{{Name: "p", Version: "1.0.0"}, {Name: "zed", Version: "1.0.0"}}}
	shut := porttest.NewStandinPlugin()
	shut.OpenErr = un
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "p", Version: "1.0.0"}, shut)
	ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0", Op: "entries"}
	ch, ref, err := coreapi.PluginRecord(t.Context(), w.Ports(), ask)
	next, ok := coreapi.PluginNext(err)
	if ch != nil || ref != nil || !ok || next != "gragas plugin approve --from-lock" || !strings.Contains(err.Error(), "p 1.0.0, zed 1.0.0") {
		t.Errorf("PluginRecord = %v, %+v, %v, on %q; want the lock's plugins and their line", ch, ref, err, next)
	}
}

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
			w, l, ask := releaseWorld(t, testedIdentity("0.1.0"), "2.5.0", "0.2.0")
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
