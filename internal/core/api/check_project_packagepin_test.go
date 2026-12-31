package coreapi_test

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const packagePin = `{"format": 1, "level": [{"for": "all", "is": "report"}]}` + "\n"

// packaged is a project whose tree holds head, and whose merge base holds the
// same changed by atBase; with atBase nil there is no commit in common.
func packaged(t *testing.T, head map[string]string, atBase func(*porttest.Rev)) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	w, l := nestedProject(t, "format: 1\nparts: [go]\n", head)
	index := map[string]string{
		".gragas/pin.json": nestedPin, "Taskfile.yml": taskfileGated,
		"x/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"), "x/Taskfile.yml": taskfileWith,
	}
	maps.Copy(index, head)
	repo := porttest.Repo{Index: index, Bases: map[[2]string]string{{"origin/main", "HEAD"}: "", {"HEAD", "HEAD"}: "head"}}
	if atBase != nil {
		was := porttest.Rev{Commit: "c0", Files: maps.Clone(index), Links: map[string]string{}}
		atBase(&was)
		repo.Bases[[2]string{"origin/main", "HEAD"}] = "c0"
		repo.Heads = map[string]porttest.Rev{"base": was}
	}
	w.SeedRepo(w.root, repo)
	a := packages()
	a.BaseRef = "origin/main"
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	return w, l, a
}

// TestAPackagesPinIsReadAndWhatItLostIsSaid. Risk: a package's pin takes its
// folder out of the check, or what the merge base had there goes with nothing
// said.
func TestAPackagesPinIsReadAndWhatItLostIsSaid(t *testing.T) {
	t.Parallel()
	const listed = "level of all, package x: at report"
	wasPackage := func(r *porttest.Rev) { r.Files[nestedPinFile] = packagePin }
	for name, c := range map[string]struct {
		head          string
		atBase        func(*porttest.Rev)
		listed, found bool
		says          string
	}{
		"a package at both":     {head: packagePin, atBase: wasPackage, listed: true},
		"a project at the base": {head: packagePin, atBase: func(r *porttest.Rev) { r.Files[nestedPinFile] = nestedPin }, listed: true, says: "x: was a project of its own"},
		"no format":             {head: "{}\n", atBase: wasPackage, found: true},
		"no JSON":               {head: "nope\n", atBase: wasPackage, found: true},
		"broken at both":        {head: "nope\n", atBase: func(*porttest.Rev) {}},
		"it gains rulebooks":    {head: nestedPin, atBase: wasPackage, says: "x: its pin is new since the merge base, so the folder is checked here: land the pin alone on the base branch first, and it is a project of its own; the level lines of the package's pin it had do not hold here"},
		"no merge base to ask":  {head: packagePin, listed: true, says: "whether the pin of x is new since the merge base was not checked"},
	} {
		w, l, a := packaged(t, map[string]string{nestedPinFile: c.head}, c.atBase)
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if has := slices.ContainsFunc(got.Exempt, func(m string) bool { return strings.HasPrefix(m, listed) }); has != c.listed || len(got.Nested) > 0 {
			t.Errorf("%s: listed %v: %q; nested %q", name, has, got.Exempt, got.Nested)
		}
		if f := ofKind(got, model.GateUnreadRecord); (len(f) == 1) != c.found || c.found && f[0].File != nestedPinFile {
			t.Errorf("%s: findings %+v", name, f)
		}
		if c.says != "" && !slices.ContainsFunc(messages(got), func(m string) bool { return strings.HasPrefix(m, c.says) }) {
			t.Errorf("%s: not checked %q, want %q", name, messages(got), c.says)
		}
	}
}

// TestAPackagesPinBehindALinkIsAFinding. Risk: a link takes a package's lines
// away, and a line at a run says so only to whoever reads it.
func TestAPackagesPinBehindALinkIsAFinding(t *testing.T) {
	t.Parallel()
	w, l, a := packaged(t, map[string]string{"pins/x.json": packagePin, nestedPinFile: "../../pins/x.json"}, func(r *porttest.Rev) { r.Files[nestedPinFile] = packagePin })
	w.Link(w.root, nestedPinFile, "../../pins/x.json")
	got, err := checkIn(t, w, l, a)
	if f := ofKind(got, model.GateUnreadRecord); err != nil || len(f) != 1 || f[0].File != nestedPinFile {
		t.Errorf("findings %+v, %v", f, err)
	}
}

// TestAPackageBelowAProjectTheChangeAddsIsStillTheRoots. Risk: its lines go
// to a project that does not count yet, and nothing says so.
func TestAPackageBelowAProjectTheChangeAddsIsStillTheRoots(t *testing.T) {
	t.Parallel()
	head := map[string]string{nestedPinFile: nestedPin, "x/y/.gragas/pin.json": packagePin}
	w, l, a := packaged(t, head, func(r *porttest.Rev) { delete(r.Files, nestedPinFile) })
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Exempt, func(m string) bool { return strings.HasPrefix(m, "level of all, package x/y") }) {
		t.Errorf("listed %q", got.Exempt)
	}
	// where the project at x counts, the package is that project's
	w, l, a = packaged(t, head, func(*porttest.Rev) {})
	if got, err = checkIn(t, w, l, a); err != nil || slices.ContainsFunc(got.Exempt, func(m string) bool { return strings.HasPrefix(m, "level of ") }) {
		t.Errorf("under a project: listed %q, %v", got.Exempt, err)
	}
}

// TestAWrongPackagePinIsNotReady. Risk: a member nothing reads looks as if it
// held, or a folder's name reaches a plugin as a pattern.
func TestAWrongPackagePinIsNotReady(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ path, pin, says string }{
		"the project's member": {nestedPinFile, `{"format": 1, "places": {}}` + "\n", "the rest is the project's, in .gragas/pin.json"},
		"a wrong line":         {nestedPinFile, `{"format": 1, "level": [{"for": "all", "is": "loud"}]}` + "\n", nestedPinFile + ":1"},
		"a folder of pattern":  {"*/.gragas/pin.json", packagePin, "a package cannot have"},
	} {
		w, l, a := packaged(t, map[string]string{c.path: c.pin}, func(*porttest.Rev) {})
		if _, err := checkIn(t, w, l, a); !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: err %v, want not ready saying %q", name, err, c.says)
		}
	}
}

// TestStatusCountsTheRulesAPackagesLineNames. Risk: status reads the
// project's lines alone, and says no rule is quieter anywhere.
func TestStatusCountsTheRulesAPackagesLineNames(t *testing.T) {
	t.Parallel()
	for pin, want := range map[string]bool{packagePin: true, `{"format": 1}` + "\n": false} {
		w := tableWorld(t)
		files := map[string]string{}
		for name, text := range projBook(goRules(rule("go.errors.1", "active", "task", "gate"))) {
			files["book/"+name] = text
		}
		files[".git"], files[".gragas/pin.json"] = "gitdir: elsewhere\n", onePin(`"name":"example","source":"book"`, `"part:go"`)
		files["svc/.gragas/manifest.json"], files["svc/.gragas/pin.json"] = jsonLine("format: 1\nparts: [go]\n"), pin
		root := w.Seed("proj", files)
		p := w.Ports()
		got, err := coreapi.StatusAt(t.Context(), p, string(root), pinFile, coreapi.StatusAsk{Engine: "v1.0.0", Files: packages().Files, Contracts: p.Schema})
		if err != nil {
			t.Fatal(err)
		}
		if (got.RulesAtLevel > 0) != want {
			t.Errorf("%q: %d rules at a level", pin, got.RulesAtLevel)
		}
	}
}

// TestAPackagesLineReachesTheBuild: init builds the placed files with a
// package's lines, in its folder.
// Planted failure: the build is handed the pin's lines alone.
func TestAPackagesLineReachesTheBuild(t *testing.T) {
	t.Parallel()
	l := levelledWorld(t)
	first := l.w.Seed("proj", gitDir())
	l.host(first)
	l.apply(t, first)
	pin, _ := l.w.File(first, ".gragas/pin.json")
	kept := l.w.Seed("kept", map[string]string{
		".git": "gitdir: elsewhere\n", ".gragas/pin.json": pin,
		"web/.gragas/pin.json": `{"format": 1, "level": [{"for": "rule:std.errors.1", "is": "report"}]}` + "\n",
	})
	l.host(kept)
	l.built, l.f.Files.Manifest = nil, ".gragas/manifest.json"
	l.apply(t, kept)
	want := []plugin.RuleLevel{{Rule: "std.errors.1", Level: plugin.LevelWordReport, Folders: []string{"web"}}}
	if len(l.built) == 0 || !reflect.DeepEqual(l.built[0].Level, want) {
		t.Errorf("built %+v", l.built)
	}
}

// TestAPackagesLineReachesThePreset: preset builds the placed files with a
// package's lines, as upgrade does, which reads them by the same path.
// Planted failure: the build is handed the pin's lines alone.
func TestAPackagesLineReachesThePreset(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}, bare: true,
		ask: func(a *coreapi.ProjectAsk) { a.Files.Manifest, a.OpenHistory = ".gragas/manifest.json", nil }}
	u.files = map[string]string{
		upLock:                 presetHolds(t, u, ""),
		"web/.gragas/pin.json": `{"format": 1, "level": [{"for": "all", "is": "report"}]}` + "\n",
	}
	w, root, _, change := presetIn(t, u)
	standin := joins(w, root)
	var built []plugin.BuildRequest
	build := standin.OnBuild
	standin.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		built = append(built, in)
		return build(in)
	}
	if _, err := change(); err != nil {
		t.Fatal(err)
	}
	if len(built) == 0 || len(built[0].Level) == 0 || !slices.Equal(built[0].Level[0].Folders, []string{"web"}) {
		t.Errorf("built %+v", built)
	}
}

// TestExplainReadsAPackagesTags. Risk: check judges a folder by its
// package's tags, and explain answers by the root's.
func TestExplainReadsAPackagesTags(t *testing.T) {
	t.Parallel()
	pin, err := project.RenderPin(model.Pin{Rulebook: "example", Source: explainSource, Version: "0.9.0", Tags: model.DeclaredTags([]string{"go", "ts"}, []string{"service"}), Format: 1})
	if err != nil {
		t.Fatal(err)
	}
	more := func(b *model.Book) {
		layer := &b.Structure.Layers[0]
		ts := layer.Parts[0]
		ts.Slug = "ts"
		layer.Parts = append(layer.Parts, ts)
	}
	e := explainWorldOfBook(t, more, func(map[string]string) {}, map[string]string{".gragas/pin.json": string(pin), "y.go": "package y\n",
		"x/y.go": "package x\n", nestedPinFile: `{"format":1,"tags":["part:ts"]}` + "\n"})
	if _, err := e.explain(t, "", untooled); err != nil {
		t.Fatal(err)
	}
	root, err := e.explain(t, "", "y.go")
	if err != nil {
		t.Fatal(err)
	}
	below, err := e.explain(t, "", "x/y.go")
	if err != nil || len(below.Rules) >= len(root.Rules) || below.Unit != "x" {
		t.Errorf("unit %q, %d rules below and %d at the root, %v", below.Unit, len(below.Rules), len(root.Rules), err)
	}
}
