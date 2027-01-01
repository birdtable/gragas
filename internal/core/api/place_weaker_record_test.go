package coreapi_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	offLine     = `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"base.errors.9","text":"a off","theirs":"\"off\"","tool":"standin"}` + "\n"
	recordedOff = standinRow + offLine
	// noFolderOff is recordedOff as written before a line said its folder
	noFolderOff = standinRow + `{"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"base.errors.9","text":"a off","theirs":"\"off\"","tool":"standin"}` + "\n"
	// keptGone is that line as a write keeps it once it is gone
	keptGone     = `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker-gone","rule":"base.errors.9","text":"e off","theirs":"\"off\"","tool":"standin"}` + "\n"
	recordedGone = standinRow + `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker","rule":"base.errors.9","text":"e off","theirs":"\"off\"","tool":"standin"}` + "\n"
)

// foundRows are the lines of a tool's old findings, which gragas baseline
// writes and no other write of the record changes.
const foundRows = `{"format":1,"kind":"findings-tool","tool":"standin"}` + "\n" +
	`{"count":3,"file":"a.js","format":1,"kind":"findings","rule":"base.errors.9","tool":"standin"}` + "\n"

// exitRows are an exit and the stages as the record holds them, after its counts.
const exitRows = `{"format":2,"kind":"findings-exit","owner":"ana","rule":"base.errors.9","ticket":"owner/repo#1","tool":"lint","zero_by":"v1"}` + "\n" +
	`{"format":2,"kind":"stages","names":["build","v1"],"now":"build"}` + "\n"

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
	warnRow := `{"everywhere":true,"file":"` + ownAt + `","format":1,"kind":"weaker-value","rule":"base.errors.9","theirs":"\"warn\"","tool":"standin"}` + "\n"
	for _, command := range []string{"init", "upgrade"} {
		skipped := strings.Replace(upPin("1.0.0"), "{", `{"skip":[{"rule":"base.errors.9","reason":"r"}],`, 1)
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
			"old findings stay":              {own: ownThree, record: new(otherTool + foundRows), want: new(otherTool + recordedOff + foundRows)},
			"exits of old findings stay":     {own: ownThree, record: new(otherTool + foundRows + exitRows), want: new(otherTool + recordedOff + foundRows + exitRows)},
			"a line gone, a new one unadded": {own: ownThree, record: new(recordedGone), want: new(standinRow + keptGone)},
			"a line gone, one stays":         {own: ownThree, record: new(recordedOff + strings.TrimPrefix(recordedGone, standinRow)), want: new(recordedOff + keptGone)},
			"failed, the record stays":       {own: ownThree, record: new(recordedGone), install: failing, want: new(recordedGone)},
			"values that are the same":       {own: ownThree, install: printing(says("warn"), says("warn")), want: new(standinRow + warnRow + warnRow)},
			"no value":                       {own: ownThree, install: printing(nil), want: new(standinRow)},
			"a login":                        {own: ownThree, install: printing(says("https://me:s3cret@example.test/x")), want: new(standinRow)},
			// as check says to do of a line with no folder: the tool's lines and
			// its row out, the rest as it was, and upgrade writes the tool whole
			"rows with no folder stay":     {own: ownThree, record: new(noFolderOff), want: new(noFolderOff)},
			"those rows taken out as said": {own: ownThree, record: new(foundRows), want: new(recordedOff + foundRows)},
			"the project's place":          {own: ownThree, install: printing(inProject), want: new(standinRow)},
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
				if err := ch.Keep(open, "", "r", ""); err != nil {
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
	ports.Sandbox = &scriptedSandbox{level: model.Sandboxed}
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

// heldUpgrade is a project that holds own, at the newest release, which places
// a file of standin, with install's plugin of it. packaged, where given, is the
// files of a project with packages, over a release that names the linter files
// standin takes by itself.
func heldUpgrade(t *testing.T, own string, install func(*porttest.World, model.Root) *porttest.StandinPlugin, packaged ...map[string]string) (upProject, *porttest.World) {
	t.Helper()
	// the release's manifest of standin says it compares, as the plugin does
	compares := mergesOwn()
	compares[1] = strings.Replace(compares[1], `"build"]`, `"build", "compare"]`, 1)
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, spoil: compares}
	if len(packaged) > 0 {
		u.spoil = append(slices.Clone(u.spoil), `"warning": false, `, `"warning": false, "config": {"files": ["standin.yml"]}, `, `, "own": "project.json"`, "")
	}
	u.files = map[string]string{upLock: presetHolds(t, u, ""), ownAt: own}
	for _, files := range packaged {
		maps.Copy(u.files, files)
	}
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		install(w, rootOf(t, w))
		for _, files := range packaged {
			w.SeedRepo(rootOf(t, w), porttest.Repo{Index: files})
		}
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
	var w *porttest.World
	u.ask = func(a *coreapi.ProjectAsk) {
		runsTools(w, a)
		if len(packaged) > 0 {
			ports := w.Ports()
			readsScratch(&ports, a)
			a.Files.Manifest = ".gragas/manifest.json"
		}
	}
	w = upWorld(t, u)
	return u, w
}

// applyUpgrade upgrades u's project in w and answers the plan's sections.
func applyUpgrade(t *testing.T, w *porttest.World, u upProject) []model.Section {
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

// nothingToUpgrade says u's project in w has no upgrade left.
func nothingToUpgrade(t *testing.T, w *porttest.World, u upProject) {
	t.Helper()
	if _, refusal, err := upgradeIn(t, w, u); refusal != nil || !errors.Is(err, coreapi.ErrNothingToUpgrade) {
		t.Errorf("got %+v, %v; want nothing to upgrade", refusal, err)
	}
}

// TestAnUpgradeAtTheHeldReleaseWritesAMissingRecord: with no newer release, an
// upgrade still writes the record of a tool it can compare and that no record
// names, after which check lists the line and fails it not; then there is
// nothing to upgrade. A comparison that fails writes no record and is said.
// Risk: a project set up before the record fails for good, with a finding that
// names a command with nothing to do.
func TestAnUpgradeAtTheHeldReleaseWritesAMissingRecord(t *testing.T) {
	t.Parallel()
	for name, install := range map[string]func(*porttest.World, model.Root) *porttest.StandinPlugin{
		"a weaker line": comparingBound, "a weaker line of a tool compared by its prints": printedBound,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u, w := heldUpgrade(t, ownThree, install)
			root := rootOf(t, w)
			// a plan reads the release into the cache, which check reads it from
			if _, refusal, err := upgradeIn(t, w, u); refusal != nil || err != nil {
				t.Fatalf("got %+v, %v; want a plan", refusal, err)
			}
			if before := weakerFindings(t, w, root); len(before) != 1 || before[0].Advisory || !before[0].Fails() || !strings.Contains(before[0].Fix, "type gragas upgrade") {
				t.Fatalf("before: %+v", before)
			}
			applyUpgrade(t, w, u)
			if have, _ := w.File(root, weakerFile); have != recordedOff {
				t.Errorf("the record holds %q", have)
			}
			if after := weakerFindings(t, w, root); len(after) != 1 || !after[0].Advisory {
				t.Errorf("after: %+v", after)
			}
			nothingToUpgrade(t, w, u)
			files := heldFiles(t, w, root)
			files[ownAt] = strings.Replace(files[ownAt], "a off", "a off # again", 1)
			if after := weakerFindings(t, w, w.Seed(upRepo, files)); len(after) != 1 || !after[0].Fails() {
				t.Errorf("a line written after the record: %+v", after)
			}
		})
	}
	t.Run("nothing weaker", func(t *testing.T) {
		t.Parallel()
		u, w := heldUpgrade(t, "", comparingBound)
		applyUpgrade(t, w, u)
		if have, there := w.File(rootOf(t, w), weakerFile); !there || have != standinRow {
			t.Errorf("the record holds %q, there %v, want the tool named with no line", have, there)
		}
		nothingToUpgrade(t, w, u)
	})
}

// TestAnUpgradeThatCannotCompareWritesNoRecord: a tool that is not installed,
// and a tool with a folder, or its whole comparison, that fails, is not named in
// the record, and the plan says why.
// Risk: a tool is named over lines nobody saw, which then fail as new ones.
func TestAnUpgradeThatCannotCompareWritesNoRecord(t *testing.T) {
	t.Parallel()
	t.Run("a tool that is not installed", func(t *testing.T) {
		t.Parallel()
		u, w := heldUpgrade(t, ownThree, printedBound)
		sections := applyUpgrade(t, w, u)
		if have, there := w.File(rootOf(t, w), weakerFile); there {
			t.Errorf("a record was written: %q", have)
		}
		if !slices.ContainsFunc(sections, func(s model.Section) bool {
			return s.Title == "Tools left out of the record of your weaker lines" && strings.Contains(strings.Join(s.Lines, "\n"), "standin: ")
		}) {
			t.Errorf("the plan does not say why no record is written: %+v", sections)
		}
	})
	t.Run("one folder of two that fails", func(t *testing.T) {
		t.Parallel()
		compared := 0
		u, w := heldUpgrade(t, ownThree, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := printedBound(w, root)
			p.Facts.Build.Own = nil
			p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
				compared++
				if in.Own[0].Path == "packages/a/standin.yml" {
					return plugin.CompareResponse{}, errors.New("standin can't be compared")
				}
				return plugin.CompareResponse{}, nil
			}
			installsStandin(w)
			return p
		}, map[string]string{"standin.yml": "a off\n", "packages/a/standin.yml": "a off\n",
			"packages/a/.gragas/manifest.json": jsonLine("format: 1\nparts: [base]\n")})
		sections := applyUpgrade(t, w, u)
		if have, there := w.File(rootOf(t, w), weakerFile); there || compared < 2 {
			t.Errorf("compared %d times, the record %q", compared, have)
		}
		if !slices.ContainsFunc(sections, func(s model.Section) bool {
			return s.Title == "Tools left out of the record of your weaker lines" && strings.Contains(strings.Join(s.Lines, "\n"), "standin can't be compared")
		}) {
			t.Errorf("the plan does not say why no record is written: %+v", sections)
		}
	})
	t.Run("a comparison that fails", func(t *testing.T) {
		t.Parallel()
		u, w := heldUpgrade(t, ownThree, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := comparingBound(w, root)
			p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
				return plugin.CompareResponse{}, errors.New("it broke")
			}
			return p
		})
		sections := applyUpgrade(t, w, u)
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

// runsToPrint has p, the plugin of tool, compared by what its tool prints: its
// plan runs the tool once over the files it is handed.
func runsToPrint(w *porttest.World, p *porttest.StandinPlugin, tool string) {
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC) // a read's run is named by its instant
	p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureBuiltResults)
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: []plugin.Entry{}}, nil
	}
	p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
		at = at.Add(time.Second)
		w.Instant(at)
		if len(in.Have) > 0 {
			return plugin.PlanResponse{Final: true}, nil
		}
		return plugin.PlanResponse{Steps: []plugin.Step{{Run: &plugin.Run{Program: tool, Argv: []string{}}}}}, nil
	}
}

// runsTools gives ask what the command runs a tool with: a sandbox, the steps,
// the journal and the reader that takes its turn at the folder's lock.
func runsTools(w *porttest.World, a *coreapi.ProjectAsk) {
	p := w.Ports()
	a.Plugins.Steps, a.Plugins.Sandbox, a.Plugins.FileJournal = p.Steps, &scriptedSandbox{level: model.Sandboxed}, p.FileJournal
	a.Plugins.Clock, a.Plugins.Reads = p.Clock, coreapi.NewReads(p.Lock)
	a.Plugins.Command, a.Plugins.Engine = "upgrade", "v0.0.0-test"
}

// installsStandin has standin and its answer to a run on this machine.
func installsStandin(w *porttest.World) {
	w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
	w.SeedStep("standin", plugin.Result{Kind: plugin.KindRun})
}

// printedBound is comparingBound compared by what standin prints.
func printedBound(w *porttest.World, root model.Root) *porttest.StandinPlugin {
	p := comparingBound(w, root)
	runsToPrint(w, p, "standin")
	return p
}

// TestAPlanThatRunsNoToolNamesTheUpgradeThatRecordsIt: init, and an upgrade
// that moves the release, start no tool that is compared by what it prints. Where
// the project has a linter file of one, they write no name of it in the record
// and name gragas upgrade as a step.
// Risk: a tool is run before its packages are installed, or a project is left
// with failing lines and no command named that records them.
func TestAPlanThatRunsNoToolNamesTheUpgradeThatRecordsIt(t *testing.T) {
	t.Parallel()
	for _, command := range []string{"init", "upgrade"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			asked := 0
			got := placers()[command](t, map[string]string{ownAt: ownThree}, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := printedBound(w, root)
				compare := p.OnCompare
				p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
					asked++
					return compare(in)
				}
				installsStandin(w)
				return p
			})
			if got.word != model.Done {
				t.Fatalf("not applied: %s %s", got.word, got.why)
			}
			if have, there := got.w.File(got.root, weakerFile); asked != 0 || there && strings.Contains(have, `"tool":"standin"`) {
				t.Errorf("compared %d times, the record %q", asked, have)
			}
			if !slices.ContainsFunc(got.plan.Sections, func(s model.Section) bool {
				return s.Title == "After the packages are installed" && strings.Contains(strings.Join(s.Lines, "\n"), "and these files are written and added to git, type gragas upgrade: it runs standin")
			}) {
				t.Errorf("the step is not named: %+v", got.plan.Sections)
			}
		})
	}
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
