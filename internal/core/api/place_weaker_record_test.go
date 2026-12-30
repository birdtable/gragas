package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	offLine      = `{"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"base.errors.9","text":"a off","theirs":"\"off\"","tool":"standin"}` + "\n"
	recordedOff  = standinRow + offLine
	recordedGone = standinRow + `{"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"base.errors.9","text":"e off","theirs":"\"off\"","tool":"standin"}` + "\n"
)

// TestInitAndUpgradeWriteTheRecordOfWeakerLines: init and upgrade write a
// tool the record does not name once, with each weaker line no skip covers,
// its name alone where there is none; of a tool it names the lines only go;
// a comparison that did not run whole names nothing; and preset writes none.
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
	// printing is comparingBound whose weaker lines have no line of a file, as
	// a config that is code, each with a value of theirs
	printing := func(theirs ...func(model.Root) canon.Value) func(*porttest.World, model.Root) *porttest.StandinPlugin {
		return func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := comparingBound(w, root)
			p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
				out := plugin.CompareResponse{Lines: []plugin.CompareLine{}}
				for _, value := range theirs {
					looser := true
					line := plugin.CompareLine{File: in.Own[0].Path, Rule: "base.errors.9", Verdict: plugin.VerdictWeaker, Looser: &looser, Folders: []string{}}
					if value != nil {
						line.Theirs = value(root)
					}
					out.Lines = append(out.Lines, line)
				}
				return out, nil
			}
			return p
		}
	}
	says := func(text string) func(model.Root) canon.Value {
		return func(model.Root) canon.Value { return canon.String(text) }
	}
	inProject := func(root model.Root) canon.Value { return canon.Object{"at": canon.String(string(root) + "/x")} }
	warnRow := `{"file":"` + ownAt + `","folder":"","format":1,"kind":"weaker-value","rule":"base.errors.9","theirs":"\"warn\"","tool":"standin"}` + "\n"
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
			"a skipped line":                 {own: ownThree, pin: skipped, want: new(standinRow)},
			"a failed comparison":            {own: ownThree, install: failing},
			"a tool named with no line":      {own: ownThree, record: new(standinRow), want: new(standinRow)},
			"only another tool named":        {own: ownThree, record: new(otherTool), want: new(otherTool + recordedOff)},
			"a line gone, a new one unadded": {own: ownThree, record: new(recordedGone), want: new(standinRow)},
			"a line gone, one stays":         {own: ownThree, record: new(recordedOff + strings.TrimPrefix(recordedGone, standinRow)), want: new(recordedOff)},
			"failed, the record stays":       {own: ownThree, record: new(recordedGone), install: failing, want: new(recordedGone)},
			"values that are the same":       {own: ownThree, install: printing(says("warn"), says("warn")), want: new(standinRow + warnRow + warnRow)},
			"no value":                       {own: ownThree, install: printing(nil), want: new(standinRow)},
			"a login":                        {own: ownThree, install: printing(says("https://me:s3cret@example.test/x")), want: new(standinRow)},
			"the project's place":            {own: ownThree, install: printing(inProject), want: new(standinRow)},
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
		if have, there := got.w.File(got.root, weakerFile); !there || have != standinRow {
			t.Errorf("%s %s: the record holds %q, there %v, want the tool named with no line", got.word, got.why, have, there)
		}
	})
}

// weakerFindings is what a check of the project at root in w finds of its
// weaker lines, at least one.
func weakerFindings(t *testing.T, w *porttest.World, root model.Root) []model.GateFinding {
	t.Helper()
	w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
	w.SeedStep("standin", plugin.Result{Kind: plugin.KindRun})
	ports := w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Files: coreapi.ProjectNames{Lock: lockPath, Holds: holdsName},
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: ports.Schema, Fetch: true}}
	ask.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	ask.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal,
		Clock: ports.Clock, Root: root, Command: "check", Engine: "v0.0.0-test"}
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

// TestAnUpgradeAtTheHeldReleaseWritesAMissingRecord: with no newer release, an
// upgrade still writes the record of a tool it can compare and that no record
// names, after which check lists the line and fails it not; then there is
// nothing to upgrade. A comparison that fails writes no record and is said.
// Risk: a project set up before the record fails for good, with a finding that
// names a command with nothing to do.
func TestAnUpgradeAtTheHeldReleaseWritesAMissingRecord(t *testing.T) {
	t.Parallel()
	// the release's manifest of standin says it compares, as the plugin does
	compares := mergesOwn()
	compares[1] = strings.Replace(compares[1], `"build"]`, `"build", "compare"]`, 1)
	held := func(t *testing.T, own string, install func(*porttest.World, model.Root) *porttest.StandinPlugin) (upProject, *porttest.World) {
		t.Helper()
		u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: compares}
		u.files = map[string]string{upLock: presetHolds(t, u, ""), ownAt: own}
		u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			t.Helper()
			install(w, rootOf(t, w))
			// the fixture's book has no part for check to take the pin's tag from
			w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
				book, ok := bookIn(data)
				book.Structure.Layers = []model.Layer{{Slug: "core", Parts: []model.Part{{Slug: "base"}}}}
				book.Rules = append(book.Rules, model.Rule{ID: "base.errors.9", Status: model.Active, Strength: model.Must,
					Bindings: []model.Binding{{Tool: "standin", Target: "source", Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: map[string]any{}, Options: map[string]any{}}}})
				return book, ok
			})
			approvesShipped(w, u.release(t, "1.0.0"))
		}
		return u, upWorld(t, u)
	}
	apply := func(t *testing.T, w *porttest.World, u upProject) []model.Section {
		t.Helper()
		ch, refusal, err := upgradeIn(t, w, u)
		if refusal != nil || err != nil {
			t.Fatalf("got %+v, %v; want a plan", refusal, err)
		}
		out, ok := ch.Preview(t.Context())
		if !ok {
			t.Fatalf("the plan was not made: %+v", out)
		}
		if got := ch.Apply(t.Context(), ""); got.Word != model.Done {
			t.Fatalf("not applied: %+v", got)
		}
		return out.Plan.Sections
	}
	nothing := func(t *testing.T, w *porttest.World, u upProject) {
		t.Helper()
		if _, refusal, err := upgradeIn(t, w, u); refusal != nil || !errors.Is(err, coreapi.ErrNothingToUpgrade) {
			t.Errorf("got %+v, %v; want nothing to upgrade", refusal, err)
		}
	}
	t.Run("a weaker line", func(t *testing.T) {
		t.Parallel()
		u, w := held(t, ownThree, comparingBound)
		root := rootOf(t, w)
		// a plan reads the release into the cache, which check reads it from
		if _, refusal, err := upgradeIn(t, w, u); refusal != nil || err != nil {
			t.Fatalf("got %+v, %v; want a plan", refusal, err)
		}
		if before := weakerFindings(t, w, root); len(before) != 1 || before[0].Advisory || !strings.Contains(before[0].Fix, "type gragas upgrade") {
			t.Fatalf("before: %+v", before)
		}
		apply(t, w, u)
		if have, _ := w.File(root, weakerFile); have != recordedOff {
			t.Errorf("the record holds %q", have)
		}
		if after := weakerFindings(t, w, root); len(after) != 1 || !after[0].Advisory {
			t.Errorf("after: %+v", after)
		}
		nothing(t, w, u)
	})
	t.Run("nothing weaker", func(t *testing.T) {
		t.Parallel()
		u, w := held(t, "", comparingBound)
		apply(t, w, u)
		if have, there := w.File(rootOf(t, w), weakerFile); !there || have != standinRow {
			t.Errorf("the record holds %q, there %v, want the tool named with no line", have, there)
		}
		nothing(t, w, u)
	})
	t.Run("a comparison that fails", func(t *testing.T) {
		t.Parallel()
		u, w := held(t, ownThree, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := comparingBound(w, root)
			p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
				return plugin.CompareResponse{}, errors.New("it broke")
			}
			return p
		})
		sections := apply(t, w, u)
		if have, there := w.File(rootOf(t, w), weakerFile); there {
			t.Errorf("a record was written: %q", have)
		}
		if !slices.ContainsFunc(sections, func(s model.Section) bool {
			return s.Title == "Tools left out of the record of your weaker lines" && strings.Contains(strings.Join(s.Lines, "\n"), "standin: it broke")
		}) {
			t.Errorf("the plan does not say why no record is written: %+v", sections)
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
	weaker := func(at model.Root) []model.GateFinding { return weakerFindings(t, w, at) }
	if first := weaker(root); len(first) != 1 || !first[0].Advisory || first[0].New {
		t.Errorf("the line init recorded: %+v", first)
	}
	held := heldFiles(t, w, root)
	held[ownAt] = strings.Replace(held[ownAt], "a off", "a off # again", 1)
	root = w.Seed("own", held)
	if after := weaker(root); len(after) != 1 || after[0].Advisory || !after[0].New {
		t.Errorf("a line written after init: %+v", after)
	}
}
