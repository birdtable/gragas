package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// levelled is the project's side of a release whose standin builds a line for
// each level it is handed, so a level left out changes the file it writes.
type levelledInit struct {
	w     *porttest.World
	f     coreapi.ProjectInit
	built []plugin.BuildRequest
	// compared are the entries compare was handed for std.errors.1.
	compared []plugin.Severity
	// values are the values compare was handed for it.
	values []any
	// cannot is what a build handed a change answers it can't do.
	cannot []plugin.NotDone
	// anyway has each build answer cannot, asked a change or not.
	anyway bool
}

func levelledWorld(t *testing.T) *levelledInit {
	t.Helper()
	w, _, f := placingWorld(t, placingReleaseOf(t, standinRuled(t)))
	readStandIns(w)
	w.SeedTool("standin", model.Found{Path: "/tools/standin", Version: "1.0.0"})
	w.SeedStep("standin", plugin.Result{Kind: plugin.KindRun})
	f.Parts = []string{"base"}
	return &levelledInit{w: w, f: f}
}

// gitDir is the files of a folder gragas reads as a project's repository.
func gitDir() map[string]string { return map[string]string{".git": "gitdir: elsewhere\n"} }

// standinRuled is followed with standin holding a key of its first rule.
func standinRuled(t *testing.T) string {
	t.Helper()
	book := followedBook(t)
	book.Rules[0].Bindings = append(book.Rules[0].Bindings,
		model.Binding{Tool: "standin", Target: model.TargetSource, Key: "a", Value: true, Severity: model.SeverityError})
	return bookText(t, book)
}

// host installs in root the plugins, standin's build writing the levels.
func (l *levelledInit) host(root model.Root) {
	hosted(l.w, root)
	p := reads(l.w, root)
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		l.built = append(l.built, in)
		text := releaseAndOwn(in)
		for _, row := range in.Level {
			text += "level " + row.Rule + " " + string(row.Level) + "\n"
		}
		for _, row := range in.Changed {
			text += "change " + row.Rule + " " + row.Key + "\n"
		}
		out := builtConf(text)
		if len(in.Changed) > 0 || l.anyway {
			out.NotDone = l.cannot
		}
		return out, nil
	}
	p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		for _, pkg := range in.Packages {
			for _, e := range pkg.Entries {
				if slices.Contains(e.Rules, "std.errors.1") && e.Severity != nil {
					l.compared = append(l.compared, *e.Severity)
					l.values = append(l.values, e.Value)
				}
			}
		}
		return plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}, nil
	}
}

// apply runs init in root and ends the test where it is not done.
func (l *levelledInit) apply(t *testing.T, root model.Root) {
	t.Helper()
	out := newProjectInit(t, l.w, root, l.f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
	}
}

// levelPin is the pin of root with a line that puts std.errors.1 at report
// until a day after init's, which a build handed no day takes as ended.
func (l *levelledInit) levelPin(t *testing.T, root model.Root) string {
	t.Helper()
	pin, _ := l.w.File(root, ".gragas/pin.json")
	out := strings.Replace(pin, `"tags":`, `"level":[{"for":"rule:std.errors.1","is":"report","until":"2027-01-01"}],"tags":`, 1)
	if out == pin {
		t.Fatalf("the pin took no line: %s", pin)
	}
	return out
}

// green holds gragas check over root to the file init wrote there.
func (l *levelledInit) green(t *testing.T, root model.Root) {
	t.Helper()
	if text, _ := l.w.File(root, placedAt); !strings.Contains(text, "level std.errors.1 report") {
		t.Errorf("init wrote the file without the level:\n%s", text)
	}
	ports := l.w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords(), Rows: []coreapi.Reader{{Tool: "standin", Files: []string{"a.json"}, Kind: "entries"}}}
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: root, Command: "check", Engine: "v0.0.0-test"}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: l.w.Ports().Schema}
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), ".gragas/pin.json", a)
	if err != nil || len(got.Findings) != 0 {
		t.Errorf("check of what init wrote = %+v, %v; want no finding", got.Findings, err)
	}
}

// TestInitMovesPartsWithThePinsLevels: a move of the parts builds the placed
// files with the pin's level lines, as check does, so check is green on what
// init wrote.
// Planted failure: the build is handed no levels.
func TestInitMovesPartsWithThePinsLevels(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	root := l.w.Seed("proj", gitDir())
	l.host(root)
	l.apply(t, root)
	if err := l.w.Ports().Writer.Replace(root, ".gragas/pin.json", []byte(l.levelPin(t, root))); err != nil {
		t.Fatal(err)
	}
	l.f.Parts, l.f.Moves = []string{"base", "std"}, true
	l.apply(t, root)
	l.green(t, root)
}

// TestInitOverAKeptPinBuildsWithThePinsLevels: init over a kept pin with no
// lock builds with the pin's level lines.
// Planted failure: the build is handed no levels.
func TestInitOverAKeptPinBuildsWithThePinsLevels(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	first := l.w.Seed("proj", gitDir())
	l.host(first)
	l.apply(t, first)
	kept := l.w.Seed("kept", map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": l.levelPin(t, first)})
	l.host(kept)
	l.apply(t, kept)
	l.green(t, kept)
}

// TestInitMovesPartsAndKeepsWhatWaits: a move of the parts keeps the rules that
// wait in the lock of the same release, and builds them as the lock has them.
// Planted failure: the lock written again with no waits, which puts them in
// force, or a build that is handed none.
func TestInitMovesPartsAndKeepsWhatWaits(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	root := l.w.Seed("proj", gitDir())
	l.host(root)
	l.apply(t, root)
	if err := l.w.Ports().Writer.Replace(root, ownAt, []byte("a on\n")); err != nil {
		t.Fatal(err)
	}
	text, _ := l.w.File(root, ".gragas/lock.json")
	lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	lock.Waits = []model.LockWait{{Rule: "std.errors.1", Tool: "standin", Target: model.TargetSource, Key: "a",
		Since: "2026-12-01", Waiting: model.LockSetting{Severity: model.SeverityError}}}
	waiting, err := project.WriteLockRecord(lock)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.w.Ports().Writer.Replace(root, ".gragas/lock.json", waiting); err != nil {
		t.Fatal(err)
	}
	l.f.Parts, l.f.Moves = []string{"base", "std"}, true
	l.built, l.compared = nil, nil
	l.apply(t, root)
	if now, _ := l.w.File(root, ".gragas/lock.json"); !strings.Contains(now, `"waits"`) {
		t.Errorf("the lock lost what waits: %s", now)
	}
	if len(l.built) == 0 || slices.ContainsFunc(l.built, func(in plugin.BuildRequest) bool {
		return len(in.Level) != 1 || in.Level[0].Level != plugin.LevelWordReport
	}) {
		t.Errorf("built %d times, levels of the first %+v; want std.errors.1 at report", len(l.built), l.built)
	}
	if slices.Contains(l.compared, plugin.SeverityError) {
		t.Errorf("compare is handed the waiting rule in force: %v", l.compared)
	}
}

// TestInitComparesByTheLevelsOfItsDay: the lines a project holds are compared
// with the entries the pin's levels decide on init's day, so a line that has
// its last day ahead holds.
// Planted failure: compare is handed no day, where every such line has ended.
func TestInitComparesByTheLevelsOfItsDay(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	root := l.w.Seed("proj", gitDir())
	l.host(root)
	l.f.Parts = []string{"base", "std"}
	l.apply(t, root)
	pin := l.levelPin(t, root)
	kept := l.w.Seed("kept", map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": pin, ownAt: "a on\n"})
	l.host(kept)
	l.compared = nil
	l.apply(t, kept)
	if len(l.compared) != 0 {
		t.Errorf("compare is handed %v, want the rule at report", l.compared)
	}
}
