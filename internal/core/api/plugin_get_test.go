package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckSaysHowTheFolderComesByAPlugin: a check that finds no plugin of a
// tool says the way of the folder it runs in: the upgrade in a project that pins
// a release, from its root and from below, the pinned folder in one that pins a
// folder, and the add in the rulebook's own folder.
//
// Risk: check tells a project to type the add that is refused there. Planted: the
// bundles left out of what check asks.
func TestCheckSaysHowTheFolderComesByAPlugin(t *testing.T) {
	t.Parallel()
	const add = "`gragas plugin add <folder>`"
	book := func(f map[string]string) {
		folderPin("book")(f)
		f["book/"+format.RulebookFile] = "{}\n"
	}
	for name, c := range map[string]struct {
		root model.Root
		edit func(map[string]string)
		ends string
	}{
		"a pinned release":             {"/proj", nil, "comes by `gragas upgrade`"},
		"a pinned release, from below": {"/proj/sub", nil, "comes by `gragas upgrade`"},
		"a pinned folder":              {"/proj", book, "add one with " + add + ", run in the folder of the rulebook the project pins"},
		"the rulebook's own folder":    {"/proj/book", book, "install one with " + add},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, b, _ := pinnedPlugins(t, nil, c.edit)
			if c.root == "/proj/book" {
				if _, err := w.Ports().Tree.OpenIn("/proj", "book"); err != nil {
					t.Fatal(err)
				}
			}
			p := heldPorts(w, b)
			call, _, why := coreapi.PluginAuditEntries(coreapi.AuditPlugins{Plugins: p.Plugins, Bundles: p.Bundles, Root: c.root}, nil)("zed")
			if call == nil {
				t.Fatalf("no call was made: %s", why)
			}
			_, err := call(t.Context(), auditRequest("{}"))
			if !errors.Is(err, coreapi.ErrNoPlugin) || !strings.HasSuffix(err.Error(), c.ends) {
				t.Errorf("says %v, want no plugin, ending %q", err, c.ends)
			}
		})
	}
}

// TestAnUpgradeOverPluginsNotApprovedAsksForTheLocks: the plugins of the release
// a project holds are approved once, all by one digest, so an upgrade that
// cannot open one of them ends not ready on the line that shows them all.
//
// Risk: a person approves a release's plugins one at a time, each upgrade ending
// on the next. Planted: the line of the one plugin that did not open.
func TestAnUpgradeOverPluginsNotApprovedAsksForTheLocks(t *testing.T) {
	t.Parallel()
	_, _, r, err := upgraded(t, upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0",
		plant: func(_ *testing.T, _ *porttest.World, pl *porttest.StandinPlugin) { pl.OpenErr = port.ErrNotApproved }})
	if err != nil || r == nil {
		t.Fatalf("Upgrade = %v, %v; want a stop", r, err)
	}
	if r.Word() != model.NotReady || r.Hint() != "gragas plugin approve --from-lock" || !strings.Contains(r.Observed(), "standin") {
		t.Errorf("ends %s on %q, saying %q; want not ready on the lock's line, with the plugin named", r.Word(), r.Hint(), r.Observed())
	}
}
