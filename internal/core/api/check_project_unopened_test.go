package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// failsOpen refuses to open each plugin it names, with that error.
type failsOpen struct {
	port.Plugins
	why map[string]error
}

func (f failsOpen) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	if err := f.why[ref.Name]; err != nil {
		return nil, err
	}
	return f.Plugins.Open(ctx, root, ref)
}

// Risk: a plugin that does not open hides the one behind it, and check ends
// done or does not say which plugins it is.
func TestCheckNamesEveryPluginThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	firsts := map[string]error{"not installed": port.ErrNotInstalled, "not approved": port.ErrNotApproved}
	books := map[string][]model.Rule{
		"with a rule bound":               goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck")),
		"with no rule of a plugin's tool": goRules(rule("go.errors.1", "active", "task", "lint")),
	}
	for first, why := range firsts {
		for bound, book := range books {
			t.Run(first+" "+bound, func(t *testing.T) {
				t.Parallel()
				w, l := projectOf(t, book, map[string]string{"a.go": "package p\n"}, "go")
				servedBy(w.World, l.Root, "aaa", "1.0.0", "golangci-lint")
				servedBy(w.World, l.Root, "zzz", "1.0.0", "eslint")
				ports := w.Ports()
				ports.Bundles = readsOnly{&porttest.Bundles{}}
				a := asked()
				a.Plugins = coreapi.AuditPlugins{
					Plugins: failsOpen{ports.Plugins, map[string]error{"aaa": why, "zzz": port.ErrContract}},
					Steps:   ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
					Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer,
				}
				got, err := coreapi.CheckProjectLoaded(t.Context(), ports, l, a)
				if err != nil {
					t.Fatalf("check failed: %v", err)
				}
				var said []string
				for _, n := range got.NotChecked {
					said = append(said, n.Msg)
				}
				all := strings.Join(said, "\n")
				// A plugin left uninstalled with no rule of its tool is not named.
				if !strings.Contains(all, "zzz 1.0.0") {
					t.Errorf("said %q, want the second plugin named", all)
				}
				if quiet := first == "not installed" && bound != "with a rule bound"; strings.Contains(all, "aaa 1.0.0") == quiet {
					t.Errorf("said %q, first plugin named = %v", all, !quiet)
				}
				// the second plugin is of another contract, which no approval mends
				if got.Word() != model.NotReady {
					t.Errorf("check ended %q, want it not ready", got.Word())
				}
			})
		}
	}
}

// Risk: a fresh clone with no rule of a plugin's tool turns red over a plugin
// it has no need to install.
func TestCheckSaysNothingOfAnUninstalledPluginNoRuleNeeds(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{"a.go": "package p\n"}, "go")
	servedBy(w.World, l.Root, "aaa", "1.0.0", "golangci-lint")
	ports := w.Ports()
	a := asked()
	a.Plugins = coreapi.AuditPlugins{
		Plugins: failsOpen{ports.Plugins, map[string]error{"aaa": port.ErrNotInstalled}},
		Steps:   ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer,
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "aaa") {
			t.Errorf("said %q", n.Msg)
		}
	}
}

// checkOneUnopened is check over a project with one installed plugin that does
// not open for why.
func checkOneUnopened(t *testing.T, why error, book []model.Rule) model.ProjectCheck {
	t.Helper()
	w, l := projectOf(t, book, map[string]string{"a.go": "package p\n"}, "go")
	servedBy(w.World, l.Root, "aaa", "1.0.0", "golangci-lint")
	ports := w.Ports()
	var b porttest.Bundles
	b.Put(string(l.Root), model.PluginRef{Name: "aaa", Version: "1.0.0"}, listManifest("aaa", "1.0.0"), listWasm())
	ports.Bundles = readsOnly{&b}
	a := asked()
	a.Plugins = coreapi.AuditPlugins{
		Plugins: failsOpen{ports.Plugins, map[string]error{"aaa": why}},
		Steps:   ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer,
	}
	got, err := coreapi.CheckProjectLoaded(t.Context(), ports, l, a)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	return got
}

// readsOnly reads each bundle and lists none, so no lock's approval is asked.
type readsOnly struct{ port.Bundles }

func (readsOnly) List(context.Context, string) ([]model.PluginRef, error) { return nil, nil }

// Risk: a fresh clone turns red over an approval no rule needs, or ends done
// over a plugin that no approval opens.
func TestCheckWeighsAPluginNoRuleNeedsByWhatIsWrongWithIt(t *testing.T) {
	t.Parallel()
	noRule := goRules(rule("go.errors.1", "active", "task", "lint"))
	ruled := goRules(rule("go.errors.1", "active", "golangci-lint", "errcheck"))
	for name, c := range map[string]struct {
		why   error
		book  []model.Rule
		ready bool
	}{
		"not approved":                  {port.ErrNotApproved, noRule, true},
		"not approved, a rule bound":    {port.ErrNotApproved, ruled, false},
		"a bad manifest":                {port.ErrManifest, noRule, false},
		"not the bundle the lock holds": {port.ErrDigest, noRule, false},
		"another contract":              {port.ErrContract, noRule, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := checkOneUnopened(t, c.why, c.book)
			var said []string
			for _, n := range got.NotChecked {
				said = append(said, n.Msg)
			}
			all := strings.Join(said, "\n")
			if !strings.Contains(all, "aaa 1.0.0") {
				t.Errorf("said %q, want the plugin named", all)
			}
			if ready := got.Word() != model.NotReady; ready != c.ready {
				t.Errorf("check ended %q, ready = %v want %v", got.Word(), ready, c.ready)
			}
			if c.ready && (!strings.Contains(all, "no rule of this project needs it") || !strings.Contains(all, "gragas plugin approve aaa@1.0.0")) {
				t.Errorf("said %q, want why it ends nothing and the line that approves it", all)
			}
		})
	}
}

// Risk: a harness plugin is not approved, so the agent files it wrote are not
// held, and check does not say so.
func TestCheckSaysTheAgentFilesOfAnUnapprovedHarnessWereNotHeld(t *testing.T) {
	t.Parallel()
	const wrote = "rules\n"
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")),
		map[string]string{"a.go": "package p\n", "AGENTS.md": wrote}, "go")
	l.Records.Lock = &model.LockRecord{Written: []model.WrittenFile{
		{Path: "AGENTS.md", Digest: model.Digest(digest.Prefixed([]byte(wrote))), Plugin: "fixture"},
	}}
	servedBy(w.World, l.Root, "fixture", "1.0.0", "golangci-lint")
	var b porttest.Bundles
	b.Put(string(l.Root), model.PluginRef{Name: "fixture", Version: "1.0.0"}, harnessManifest("fixture", "1.0.0"), listWasm())
	ports := w.Ports()
	ports.Bundles = &b
	a := asked()
	a.Plugins = coreapi.AuditPlugins{
		Plugins: failsOpen{ports.Plugins, map[string]error{"fixture": port.ErrNotApproved}},
		Steps:   ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer,
	}
	a.Line = func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	got, err := coreapi.CheckProjectLoaded(t.Context(), ports, l, a)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	var said []string
	for _, n := range got.NotChecked {
		said = append(said, n.Msg)
	}
	all := strings.Join(said, "\n")
	for _, want := range []string{"the agent files were not held", "harness plugin fixture 1.0.0 is not approved", "no rule of this project needs it"} {
		if !strings.Contains(all, want) {
			t.Errorf("said %q, want %q", all, want)
		}
	}
	// the placed file was not held, so the run is not ready, though no rule
	// needs the plugin
	ending := got.Unjudged()
	if got.Word() != model.NotReady || len(ending) != 1 || ending[0].Cause != model.CausePlugin ||
		ending[0].Next != "gragas plugin approve fixture@1.0.0" || !strings.Contains(ending[0].Msg, ending[0].Next) {
		t.Errorf("check ended %q by %+v, want not ready with the line that approves the plugin", got.Word(), ending)
	}
}

// Risk: check says no rule needs a plugin whose tool a rule binds, where the
// tool is read without it.
func TestCheckDoesNotSayAPluginOfABoundToolIsUnneeded(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "conftest", "deny_x")), map[string]string{"a.go": "package p\n"}, "go")
	servedBy(w.World, l.Root, "aaa", "1.0.0", "conftest")
	var b porttest.Bundles
	b.Put(string(l.Root), model.PluginRef{Name: "aaa", Version: "1.0.0"},
		[]byte(strings.Replace(string(listManifest("aaa", "1.0.0")), `"tool": "standin"`, `"tool": "conftest"`, 1)), listWasm())
	ports := w.Ports()
	ports.Bundles = readsOnly{&b}
	a := asked()
	a.Plugins = coreapi.AuditPlugins{
		Plugins: failsOpen{ports.Plugins, map[string]error{"aaa": port.ErrNotApproved}},
		Steps:   ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer,
	}
	got, err := coreapi.CheckProjectLoaded(t.Context(), ports, l, a)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	var said []string
	for _, n := range got.NotChecked {
		said = append(said, n.Msg)
	}
	all := strings.Join(said, "\n")
	if !strings.Contains(all, "aaa 1.0.0") || strings.Contains(all, "no rule of this project needs it") {
		t.Errorf("said %q, want the plugin named and not said unneeded", all)
	}
}

// Risk: a run that was stopped, or plugins that could not be closed, are said
// as one plugin that was not read.
func TestCheckWordsAStoppedRunAsItIs(t *testing.T) {
	t.Parallel()
	got := checkOneUnopened(t, context.Canceled, goRules(rule("go.errors.1", "active", "task", "lint")))
	var said []string
	for _, n := range got.NotChecked {
		said = append(said, n.Msg)
	}
	if all := strings.Join(said, "\n"); !strings.Contains(all, "the run was stopped before the installed plugins were read: ") {
		t.Errorf("said %q", all)
	}
}

// Risk: a harness that does not render ends a run done,
// or a project with no placed agent file is held for its harness.
func TestCheckHoldsOnlyPlacedAgentFilesToTheirHarness(t *testing.T) {
	t.Parallel()
	const wrote = "rules\n"
	for _, c := range []struct {
		name   string
		placed []model.WrittenFile
		ends   int
	}{
		{"a harness that fails", []model.WrittenFile{{Path: "AGENTS.md", Digest: model.Digest(digest.Prefixed([]byte(wrote))), Plugin: "fixture"}}, 1},
		{"no placed file", nil, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rules := goRules(rule("go.errors.1", "active", "task", "lint"))
			// the render loads the project again by its pin, so the folder holds
			// the repository mark, the pin and the rulebook the pin names
			files := map[string]string{".git": "", ".gragas/pin.json": nestedPin, "a.go": "package p\n", "AGENTS.md": wrote}
			for name, data := range projBook(rules) {
				files["book/"+name] = data
			}
			w, l := projectOf(t, rules, files, "go")
			seedsBookQueries(w.World)
			l.Records.Lock = &model.LockRecord{Written: c.placed}
			servedBy(w.World, l.Root, "fixture", "1.0.0", "golangci-lint")
			var b porttest.Bundles
			b.Put(string(l.Root), model.PluginRef{Name: "fixture", Version: "1.0.0"}, harnessManifest("fixture", "1.0.0"), listWasm())
			ports := w.Ports()
			ports.Bundles = &b
			if c.ends > 0 {
				// approved as a row of the stand-in in memory, so the run gets past
				// the approval to the render, which fails: the world holds none of
				// the queries gragas ships, which the agent index reads
				bundle, err := b.Read(t.Context(), string(l.Root), model.PluginRef{Name: "fixture", Version: "1.0.0"})
				if err != nil {
					t.Fatal(err)
				}
				w.SeedApproval(model.Approval{Digest: bundle.Read, Ref: "fixture@1.0.0", Grants: bundle.Read})
			}
			a := asked()
			a.Plugins = coreapi.AuditPlugins{
				Plugins: failsOpen{ports.Plugins, map[string]error{"fixture": errors.New("broken")}},
				Steps:   ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
				Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer,
			}
			a.Files = coreapi.ProjectNames{Lock: ".gragas/lock.json", Manifest: ".gragas/manifest.json"}
			a.Line = func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
			w.SeedRepo(l.Root, porttest.Repo{Index: map[string]string{"a.go": "package p\n", "AGENTS.md": wrote}})
			a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
			got, err := coreapi.CheckProjectLoaded(t.Context(), ports, l, a)
			if err != nil {
				t.Fatalf("check failed: %v", err)
			}
			var ending []model.NotChecked
			for _, n := range got.Unjudged() {
				if strings.Contains(n.Msg, "the agent files were not held") {
					ending = append(ending, n)
				}
			}
			if len(ending) != c.ends {
				t.Fatalf("check held %+v, want %d rows of the agent files", ending, c.ends)
			}
			if c.ends > 0 && (got.Word() != model.NotReady || ending[0].Cause != model.CausePlugin || ending[0].Next == "") {
				t.Errorf("check ended %q by %+v, want not ready with a line to type", got.Word(), ending)
			}
			if c.ends > 0 && !strings.Contains(ending[0].Msg, "the shipped queries") {
				t.Errorf("the row says %q, want the render's own reason", ending[0].Msg)
			}
		})
	}
}
