package coreapi_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// What a whole check counts as held: a rule must never count where no check
// has looked at it, or where the run says of it that it does not hold.

// wantHolds fails unless the record of got counts held rules and leaves open
// these, each as "rule: why".
func wantHolds(t *testing.T, got model.ProjectCheck, held int, open ...string) {
	t.Helper()
	if got.Holds == nil {
		t.Fatalf("no record: %+v", got.NotChecked)
	}
	var said []string
	for _, o := range got.Holds.Open {
		said = append(said, fmt.Sprintf("%s: %s", o.Rule, o.Why))
	}
	if got.Holds.Held != held || !slices.Equal(said, open) {
		t.Errorf("held %d, open %q; want %d, %q: %+v %+v", got.Holds.Held, said, held, open, got.Findings, got.NotChecked)
	}
}

// Planted failure: a rule counted as held in the run that calls its setting
// weaker, or says it was not judged.
func TestAWeakerOrUnjudgedEntryLeavesItsRuleOpen(t *testing.T) {
	t.Parallel()
	partial, at := true, "overrides[0]"
	for name, c := range map[string]struct {
		severity plugin.Severity
		except   []plugin.Except
		held     int
		open     []string
	}{
		"as the rulebook's": {severity: "error", held: 1},
		"weaker":            {severity: "warning", open: []string{"go.errors.1: its tool config does not hold it"}},
		"not judged": {severity: "error", except: []plugin.Except{{Partial: &partial, At: &at}},
			open: []string{"go.errors.1: a setting of it was not judged"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorldOf(t, testedIdentity("0.1.0"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n"})
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.Facts.Needs = []string{plugin.FeatureEntryExcept}
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Severity: &c.severity, Except: append([]plugin.Except{}, c.except...)}}}, nil
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			wantHolds(t, got, c.held, c.open...)
		})
	}
}

// Planted failure: a rule of rule files counted as not compared, or as held
// though no file has it.
func TestARuleFileHeldAndOneMissingAreCounted(t *testing.T) {
	t.Parallel()
	got := astGrepCheckOf(t, goRules(evalRule(), execRule()), map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet})
	wantHolds(t, got, 1, "go.errors.2: its tool entry is not set")
	if r := got.Holds.Required; r == nil || r.NotHeld != 1 || r.NotCompared != 0 {
		t.Errorf("Required = %+v; want one rule not held and none not compared", r)
	}
}

// Planted failure: a rule held in the root counted as held while a package's
// config was not read.
func TestAPackageNotReadLeavesItsRulesOpen(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{
		"Taskfile.yml": taskfileWith, "pkg/Taskfile.yml": "{{{\n",
		"pkg/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
	}, "go")
	got, err := checkIn(t, w, l, packages())
	if err != nil {
		t.Fatal(err)
	}
	wantHolds(t, got, 0, "go.errors.1: it could not be compared")
}

// Planted failure: a race check that found no go statement counts its rule as
// held, though a file was not read.
func TestARaceCheckWithAFileUnreadLeavesItsRuleOpen(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		text string
		held int
		open []string
	}{
		"every file read": {text: "package p\n", held: 1},
		"one not read":    {text: "package p\nfunc {\n", open: []string{"go.errors.1: it could not be compared"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"Taskfile.yml": taskfileWith, "a.go": c.text}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "gragas", "go-race")), files, "go")
			ask := tracked(t, w, l, files)
			// the task runner is read only where a tier table is held
			ask.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			got, err := checkIn(t, w, l, ask)
			if err != nil {
				t.Fatal(err)
			}
			wantHolds(t, got, c.held, c.open...)
		})
	}
}

// Planted failure: a check writes over a holds file git tracks, and leaves the
// tree dirty.
func TestATrackedHoldsFileIsLeftAsItIs(t *testing.T) {
	t.Parallel()
	const at, old = ".gragas/holds.json", "as committed\n"
	var ports port.Ports
	var root model.Root
	got, _, err := placedProject{
		files: map[string]string{at: old},
		install: func(w *porttest.World, r model.Root) *porttest.StandinPlugin {
			w.SeedRepo(r, porttest.Repo{Index: map[string]string{at: old}})
			root = r
			return reads(w, r)
		},
		wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
			a.Files.Holds = ".gragas/holds.json"
			a.OpenHistory = func() (port.History, error) { return p.History, nil }
			ports = *p
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	left, err := ports.Tree.Read(root, at)
	if err != nil {
		t.Fatal(err)
	}
	said := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
		return strings.HasPrefix(n.Msg, ".gragas/holds.json was not written: ")
	})
	if string(left) != old || !said {
		t.Errorf("holds file %q, rows %+v; want it as it was, and a row that says so", left, got.NotChecked)
	}
}

// Planted failure: a shallow clone, where nothing was counted, has every rule
// of a count written down as held.
func TestNoMergeBaseLeavesTheRulesOfACountOpen(t *testing.T) {
	t.Parallel()
	files := map[string]string{"a.go": "package p\n"}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "gragas", "debt"), rule("go.errors.2", "active", "gragas", "directive")), files, "go")
	w.SeedRepo(l.Root, porttest.Repo{Index: files, Bases: map[[2]string]string{{"origin/main", "HEAD"}: ""}})
	a := asked()
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Findings) == 0 {
		t.Error("no finding that the merge base was not found")
	}
	wantHolds(t, got, 0, "go.errors.1: it could not be compared", "go.errors.2: it could not be compared")
}

// Planted failure: outside git the first check writes the holds file and no
// later one does, so status reads it as old for good.
func TestOutsideGitALaterCheckWritesTheHoldsFileAgain(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "gragas", "debt")), map[string]string{"a.go": "package p\n", ".gragas/pin.json": "{}\n"}, "go")
	a := asked()
	a.Files.Holds = ".gragas/holds.json"
	a.OpenHistory = func() (port.History, error) { return nil, errors.New("not a git repository") }
	written := func() string {
		t.Helper()
		if _, err := checkIn(t, w, l, a); err != nil {
			t.Fatal(err)
		}
		b, err := w.Ports().Tree.Read(l.Root, ".gragas/holds.json")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	first := written()
	if err := w.Ports().Writer.Replace(l.Root, l.PinPath, []byte("{ }\n")); err != nil {
		t.Fatal(err)
	}
	if written() == first {
		t.Error("the holds file is as the first check left it")
	}
}
