package coreapi_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// releaseWorld is a project whose book has the identity given, binds the
// tool lint-a and is read through a plugin that finds lint-a at found. The
// ask holds the engine given and names a lock file but no state file, so no
// withdrawn list is read.
func releaseWorld(t *testing.T, identity, found, engine string) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	return releaseWorldOf(t, identity, found, engine, map[string]string{"a.json": "{}\n"})
}

// releaseBook is the files of a book with the identity given whose one rule
// binds key of lint-a.
func releaseBook(identity, key string) map[string]string {
	return map[string]string{
		"rulebook.yaml":                 identity,
		"structure.yaml":                projStructure,
		"sources.yaml":                  projSources,
		"language/go/rules/errors.yaml": goRules(rule("go.errors.1", "active", "lint-a", key)),
		"language/ts/rules/style.yaml":  "format: 3\npart: ts\nconcern: style\nrules: []\n",
	}
}

// releaseWorldOf is releaseWorld with the project's files given, which hold
// a.json, the file the plugin reads.
func releaseWorldOf(t *testing.T, identity, found, engine string, files map[string]string) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	const tool = "lint-a"
	w := porttest.NewWorld(t)
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	book := w.Seed("/book", releaseBook(identity, "k"))
	root := w.Seed("/proj", files)
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: found})
	w.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	p := servedBy(w, root, "a-lint", "1.0.0", tool)
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true}}}, nil
	}
	pw := projWorld{w, book, root}
	l := project.Loaded{Root: root, Rulebook: book, PinPath: ".gragas/pin.json", Folder: ".", Pin: model.Pin{Rulebook: "example", Source: "book", Tags: []string{"part:go"}, Format: 1}}
	a := tracked(t, pw, l, map[string]string{})
	ports := w.Ports()
	ports.Sandbox = &scriptedSandbox{level: model.Isolated}
	a.Readers = coreapi.Readers{Rows: []coreapi.Reader{{Tool: tool, Files: []string{"a.json"}, Kind: "entries"}}}
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: root, Command: "check", Engine: "v0.0.0-test"}
	a.Files = coreapi.ProjectNames{Lock: ".gragas/lock.json"}
	a.Engine = engine
	return pw, l, a
}

// testedAt is the book's identity with a tested set that holds lint-a at
// 2.5.0 and asks for the engine minimum given.
func testedAt(minEngine string) string {
	return bookIdentity + "tested:\n  tools:\n    - {name: lint-a, version: 2.5.0}\n  min_engine: " + minEngine + "\n"
}

// notCheckedWith is the rows of p whose message starts with prefix.
func notCheckedWith(p model.ProjectCheck, prefix string) []model.NotChecked {
	var out []model.NotChecked
	for _, n := range p.NotChecked {
		if strings.HasPrefix(n.Msg, prefix) {
			out = append(out, n)
		}
	}
	return out
}

// TestCheckHoldsTheBuildToTheReleasesEngineMinimum: a build below the
// minimum the pinned release asks for ends the run not ready, naming both
// versions (S40); a build at or past it is checked; a build whose version
// names no release is checked with a row that says the minimum was not, and
// that row names no tool, so it does not end the run.
//
// Risk: a release that needs a newer engine read by an older one, whose
// reading of its fields is not the release's. Planted: the comparison in
// engineReady removed lets 0.0.9 through.
func TestCheckHoldsTheBuildToTheReleasesEngineMinimum(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, engine string
		notReady     bool
		row          bool
	}{
		{name: "below the minimum", engine: "v0.0.9", notReady: true},
		{name: "at the minimum", engine: "v0.1.0"},
		{name: "past it, a prerelease", engine: "v0.2.0-rc.1"},
		{name: "an unstamped build", engine: "(devel)", row: true},
		{name: "a build that recorded none", engine: "", row: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorld(t, testedAt("0.1.0"), "2.5.0", c.engine)
			got, err := checkIn(t, w, l, a)
			if c.notReady {
				if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "0.0.9") || !strings.Contains(err.Error(), "0.1.0") {
					t.Fatalf("err = %v, want not ready naming 0.0.9 and 0.1.0", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			rows := notCheckedWith(got, project.NotCheckedEngine)
			if c.row != (len(rows) == 1) || len(rows) > 1 {
				t.Fatalf("engine rows = %+v, want one: %v", rows, c.row)
			}
			if c.row && (rows[0].Tool != "" || got.Word() != model.Done) {
				t.Errorf("the row %+v ends the run %s, want done", rows[0], got.Word())
			}
		})
	}
}

// TestCheckFindsAToolOutsideTheTestedSet: a tool this run found at a version
// the pinned release's tested set does not hold is a finding of its own kind,
// naming the versions the set holds; one at a version it holds is none; a
// release with no tested set gives a row that names no tool, never a
// finding, since the set is not known (cli.output.9).
//
// Risk: an untested tool version passes in silence. Planted: releaseChecks's
// skip of a tested row taken out gives the clean control a finding.
func TestCheckFindsAToolOutsideTheTestedSet(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, identity, found string
		finding, row          bool
	}{
		{name: "outside the set", identity: testedAt("0.1.0"), found: "2.4.0", finding: true},
		{name: "in the set", identity: testedAt("0.1.0"), found: "2.5.0"},
		{name: "no tested set", identity: bookIdentity, found: "2.4.0", row: true},
		{name: "a set that names no tool", identity: bookIdentity + "tested:\n  min_engine: 0.1.0\n", found: "2.4.0", row: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorld(t, c.identity, c.found, "v1.0.0")
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateUntestedVersion)
			if c.finding != (len(f) == 1) || len(f) > 1 {
				t.Fatalf("findings = %+v, want one: %v", got.Findings, c.finding)
			}
			if c.finding && (f[0].Entity != "tool lint-a" || !strings.Contains(f[0].Msg, "lint-a 2.4.0") || !strings.Contains(f[0].Msg, "holds 2.5.0") || f[0].Fix == "") {
				t.Errorf("finding = %+v, want lint-a 2.4.0 against 2.5.0, with a fix", f[0])
			}
			if got.Word() != model.Done || got.FailOn([]model.GateKind{model.GateInstalledFileDiffers, model.GateUpgradeOwed}) || got.FailOn([]model.GateKind{model.GateUntestedVersion}) != c.finding {
				t.Errorf("the run ends %s; an untested version is no refusal, and fails only where fail-on names it", got.Word())
			}
			rows := notCheckedWith(got, "tool versions:")
			if c.row != (len(rows) == 1) || len(rows) > 1 || c.row && (rows[0].Tool != "" || !strings.Contains(rows[0].Msg, "lint-a 2.4.0")) {
				t.Errorf("tool version rows = %+v, want one naming lint-a 2.4.0 and no tool: %v", rows, c.row)
			}
		})
	}
}

// TestCheckFindsALockBehindThePin: a lock that holds another release than
// the pin's is a finding (an upgrade owed, S14), at the lock, saying whether
// it is behind; a lock that holds the pin's release is none, and so is a
// project with no lock or a pin of a folder.
//
// Risk: a bumped pin read as if its upgrade had been accepted. Planted: the
// held != pin.Version test taken out gives the clean control a finding.
func TestCheckFindsALockBehindThePin(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, lock, pin string
		bumped          string // the pin's own version where AtLock moved it to the lock's
		how             string // "" when no finding
	}{
		{name: "behind", lock: "0.9.0", pin: "1.0.0", how: "is behind"},
		{name: "ahead", lock: "1.1.0", pin: "1.0.0", how: "differs from"},
		{name: "the same", lock: "1.0.0", pin: "1.0.0"},
		{name: "no lock", pin: "1.0.0"},
		{name: "a folder pin", lock: "0.9.0"},
		{name: "a pin moved to the lock", lock: "0.9.0", pin: "0.9.0", bumped: "1.0.0", how: "is behind"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorld(t, testedAt("0.1.0"), "2.5.0", "v1.0.0")
			l.Pin.Version = c.pin
			walkedPin(t, w, &l)
			l.Bumped = c.bumped
			if c.lock != "" {
				l.Records.Lock = &model.LockRecord{Release: "example", Version: c.lock}
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateUpgradeOwed)
			if (c.how != "") != (len(f) == 1) || len(f) > 1 {
				t.Fatalf("findings = %+v, want one: %v", got.Findings, c.how != "")
			}
			own := c.pin
			if c.bumped != "" {
				own = c.bumped
			}
			if c.how != "" && (f[0].File != ".gragas/lock.json" || !strings.Contains(f[0].Msg, "release "+c.lock+", which "+c.how+" the pin's "+own)) {
				t.Errorf("finding = %+v, want it at the lock, saying %q", f[0], c.how)
			}
		})
	}
}

// TestCheckFindsAnArchivedRulebook: a pin of a rulebook whose release is
// archived is a finding of its own kind, at the pin; a pinned release of a
// rulebook that is not says, in a row that names no tool, that a later
// archive was not checked; a folder pin of one that is not says nothing.
//
// Risk: a project kept on a rulebook nobody changes any more, unwarned.
// Planted: the KindArchived case taken out gives the archived book no finding.
func TestCheckFindsAnArchivedRulebook(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, identity, pin string
		finding, row        bool
	}{
		{name: "archived", identity: strings.Replace(testedAt("0.1.0"), "kind: base", "kind: archived", 1), pin: "1.0.0", finding: true},
		{name: "kept, pinned to a release", identity: testedAt("0.1.0"), pin: "1.0.0", row: true},
		{name: "kept, a folder pin", identity: testedAt("0.1.0")},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorld(t, c.identity, "2.5.0", "v1.0.0")
			l.Pin.Version = c.pin
			walkedPin(t, w, &l)
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateArchived)
			if c.finding != (len(f) == 1) || len(f) > 1 || c.finding && f[0].File != l.PinPath {
				t.Fatalf("findings = %+v, want one at the pin: %v", got.Findings, c.finding)
			}
			rows := notCheckedWith(got, project.NotCheckedArchived)
			if c.row != (len(rows) == 1) || len(rows) > 1 {
				t.Errorf("archived rows = %+v, want one: %v", rows, c.row)
			}
		})
	}
}
