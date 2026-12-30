package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	recordedOff  = `{"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"base.errors.9","text":"a off"}` + "\n"
	recordedGone = `{"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"base.errors.9","text":"e off"}` + "\n"
)

// TestInitAndUpgradeWriteTheRecordOfWeakerLines: with no record, init and
// upgrade write each weaker line no skip covers into it, empty where there is
// none; a record that is there only loses the lines that are gone; a
// comparison that did not run writes nothing; and preset writes none.
// Risk: an old project's check turns red after the steps, or a record takes in
// a line written after it, or loses one that is still there.
func TestInitAndUpgradeWriteTheRecordOfWeakerLines(t *testing.T) {
	t.Parallel()
	failing := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := comparingBound(w, root)
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{}, errors.New("it broke")
		}
		return p
	}
	for _, command := range []string{"init", "upgrade"} {
		skipped := strings.Replace(upPin("1.0.0"), "{", `{"skip":[{"rule":"base.errors.9"}],`, 1)
		for name, c := range map[string]struct {
			own     string
			record  *string
			pin     string
			install func(*porttest.World, model.Root) *porttest.StandinPlugin
			want    *string
		}{
			"no record":                      {own: ownThree, want: new(recordedOff)},
			"nothing compares":               {own: ownThree, install: joins, want: new("")},
			"a skipped line":                 {own: ownThree, pin: skipped, want: new("")},
			"a failed comparison":            {own: ownThree, install: failing},
			"a line gone, a new one unadded": {own: ownThree, record: new(recordedGone), want: new("")},
			"a line gone, one stays":         {own: ownThree, record: new(recordedOff + recordedGone), want: new(recordedOff)},
			"failed, the record stays":       {own: ownThree, record: new(recordedGone), install: failing, want: new(recordedGone)},
		} {
			// init's own release has no pin here to carry a skip
			if command == "init" && c.pin != "" {
				continue
			}
			t.Run(command+", "+name, func(t *testing.T) {
				t.Parallel()
				files := map[string]string{ownAt: c.own}
				if c.record != nil {
					files[weakerFile] = *c.record
				}
				if c.pin != "" {
					files[".gragas/pin.json"] = c.pin
				}
				install := c.install
				if install == nil {
					install = comparingBound
				}
				got := placers()[command](t, files, install)
				have, there := got.w.File(got.root, weakerFile)
				switch {
				case c.want == nil && there:
					t.Errorf("%s %s: a record was written: %q", got.word, got.why, have)
				case c.want != nil && (!there || have != *c.want):
					t.Errorf("%s %s: the record holds %q, there %v, want %q", got.word, got.why, have, there, *c.want)
				}
			})
		}
	}
	t.Run("preset writes none", func(t *testing.T) {
		t.Parallel()
		got := placers()["preset"](t, map[string]string{ownAt: ownThree}, comparingBound)
		if have, there := got.w.File(got.root, weakerFile); there {
			t.Errorf("%s %s: preset wrote %q", got.word, got.why, have)
		}
	})
	t.Run("a line kept before the yes", func(t *testing.T) {
		t.Parallel()
		got := placersKeeping(func(ch *coreapi.Change) {
			for _, open := range ch.OpenLines() {
				if err := ch.Keep(open, "", "", ""); err != nil {
					t.Errorf("keep: %v", err)
				}
			}
		})["upgrade"](t, map[string]string{ownAt: ownThree}, comparingBound)
		if have, there := got.w.File(got.root, weakerFile); !there || have != "" {
			t.Errorf("%s %s: the record holds %q, there %v, want it empty", got.word, got.why, have, there)
		}
	})
}

// TestTheFirstCheckAfterInitFailsNoLineInitRecorded: the check over what init
// wrote lists the weaker line that was there and fails it not, and fails one
// written after.
// Risk: a project with an old linter file turns red by being set up.
func TestTheFirstCheckAfterInitFailsNoLineInitRecorded(t *testing.T) {
	t.Parallel()
	got := placers()["init"](t, map[string]string{ownAt: ownThree, ".git": "gitdir: elsewhere\n"}, comparingBound)
	if got.word != model.Done {
		t.Fatalf("the project was not set up: %s %s", got.word, got.why)
	}
	w, root := got.w, got.root
	w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
	w.SeedStep("standin", plugin.Result{Kind: plugin.KindRun})
	ports := w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Files: coreapi.ProjectNames{Lock: lockPath, Holds: holdsName},
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: ports.Schema}}
	ask.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	ask.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal,
		Clock: ports.Clock, Root: root, Command: "check", Engine: "v0.0.0-test"}
	weaker := func() []model.GateFinding {
		out, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
		if err != nil {
			t.Fatal(err)
		}
		var found []model.GateFinding
		for _, f := range out.Findings {
			if strings.Contains(f.Msg, "is weaker than release") {
				found = append(found, f)
			}
		}
		if len(found) == 0 {
			t.Fatalf("no weaker line found: %+v rows %+v", out.Findings, out.NotChecked)
		}
		return found
	}
	if first := weaker(); len(first) != 1 || !first[0].Advisory || first[0].New {
		t.Errorf("the line init recorded: %+v", first)
	}
	held := heldFiles(t, w, root)
	held[ownAt] = strings.Replace(held[ownAt], "a off", "a off # again", 1)
	root = w.Seed("own", held)
	ask.Plugins.Root = root
	if after := weaker(); len(after) != 1 || after[0].Advisory || !after[0].New {
		t.Errorf("a line written after init: %+v", after)
	}
}
