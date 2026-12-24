package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestALockThatLacksARowEndsOnWhatWritesIt: over a lock that has no row for a
// plugin among the files of its release, the check's question, the approval of
// the lock and the refusal of a plugin not approved each end not ready, naming
// every plugin without a row, on init; or, where the pin names another release than
// the lock holds or gives it another content hash, on words that put the pin back
// first. A whole lock ends none, nor does one whose row names another version or
// whose release was not made with gragas release, and a folder that pins no
// release has no such lock.
//
// Risk: one approval that leaves out a plugin of the release, or a row nobody
// wrote. Planted: the question left out of each of the three; the pin not
// compared with the lock; the version compared too.
func TestALockThatLacksARowEndsOnWhatWritesIt(t *testing.T) {
	t.Parallel()
	files := []model.LockFile{
		{Path: "rulebook.json"}, {Path: "plugins/README.md"},
		{Path: "plugins/zed/1.0.0/plugin.json"}, {Path: "plugins/zed/1.0.0/plugin.wasm"},
		{Path: "plugins/fixture/2.0.0/plugin.json"}, {Path: "plugins/fixture/2.0.0/files/a.txt"},
	}
	at := func(pinned bool, version string, files []model.LockFile, rows ...model.LockPlugin) bundlesAt {
		return bundlesAt{is: pluginsAt{pinned: pinned, loaded: project.Loaded{
			Pin:     model.Pin{Rulebook: "example", Version: version, ContentHash: "h"},
			Records: project.Records{Lock: &model.LockRecord{Release: "example", Version: "0.9.0", Fingerprint: "h", Files: files, Plugins: rows}},
		}}}
	}
	zed, fixture := model.LockPlugin{Name: "zed", Version: "1.0.0"}, model.LockPlugin{Name: "fixture", Version: "2.0.0"}
	const back = "put .gragas/pin.json back to the release the lock holds, example 0.9.0 with the content hash h, and run gragas init; an upgrade comes after that"
	rehashed := at(true, "0.9.0", files, zed)
	rehashed.is.loaded.Pin.ContentHash = "other"
	for name, c := range map[string]struct {
		b    bundlesAt
		next string
		says string
	}{
		"no row":                    {at(true, "0.9.0", files), "gragas init", ": it lacks fixture 2.0.0, zed 1.0.0"},
		"one row of two":            {at(true, "0.9.0", files, zed), "gragas init", ": it lacks fixture 2.0.0"},
		"a pin at another release":  {at(true, "0.9.1", files, zed), back, ": it lacks fixture 2.0.0"},
		"a pin with another hash":   {rehashed, back, ": it lacks fixture 2.0.0"},
		"a release with no table":   {at(true, "0.9.0", files[1:]), "", ""},
		"a row for each":            {at(true, "0.9.0", files, fixture, zed), "", ""},
		"a row at another version":  {at(true, "0.9.0", files, fixture, model.LockPlugin{Name: "zed", Version: "0.1.0"}), "", ""},
		"a release with no plugin":  {at(true, "0.9.0", files[:2]), "", ""},
		"a folder with no such pin": {at(false, "0.9.0", files), "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gap := wholeLock(t.Context(), c.b, "/proj")
			if c.next == "" {
				if gap != nil {
					t.Fatalf("ends on %v, want nothing said", gap)
				}
				return
			}
			trust := approvals{}
			_, shown := ShowLock(t.Context(), c.b, trust, nil, "/proj")
			_, opened := LockedPlugins{Plugins: opensNone{why: port.ErrNotApproved}, Bundles: c.b, Trust: trust}.Open(t.Context(), "/proj", model.PluginRef{Name: "zed", Version: "1.0.0"})
			for by, err := range map[string]error{
				"the lock":     gap,
				"the check":    lockApproved(t.Context(), port.Ports{Bundles: c.b, Trust: trust}, "/proj"),
				"the approval": shown, "the plugin": opened,
			} {
				next, _ := PluginNext(err)
				if !errors.Is(err, ErrNotReady) || next != c.next || !strings.HasSuffix(err.Error(), c.says) {
					t.Errorf("%s ends on %q, saying %v; want not ready, %q, ending %q", by, next, err, c.next, c.says)
				}
				if PluginProse(err) != (c.next == back) {
					t.Errorf("%s says the step %q is words: %t", by, next, PluginProse(err))
				}
			}
		})
	}
}
