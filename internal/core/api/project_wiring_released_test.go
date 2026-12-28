package coreapi_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// releasedBy is ask with the manifests of the plugins installed in
// w standing for the release's, unless ask names its own.
func releasedBy(t *testing.T, w interface{ Ports() port.Ports }, ask coreapi.ProjectWiringAsk) coreapi.ProjectWiringAsk {
	t.Helper()
	ask.Words = coreapi.WordsOf(project.Words{HookFirstLine: coreapi.HookStart(t)})
	if ask.Released != nil {
		return ask
	}
	ask.Released = map[string]plugin.Tool{}
	plugins := w.Ports().Plugins
	refs, err := plugins.List(t.Context(), string(ask.Root))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range refs {
		pl, err := plugins.Open(t.Context(), string(ask.Root), ref)
		if err != nil {
			t.Fatal(err)
		}
		m := pl.Manifest()
		ask.Released[m.Tool] = m
		if err := pl.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return ask
}

// noPlugins fails the test that asks anything of it: each method of the nil
// port it holds panics.
type noPlugins struct{ port.Plugins }

// TestInitsLinesAskNoPluginOfThisHost: the lines of a tool come from the
// manifest the release ships, and the plugin port is never asked, so a first
// init of a project needs no approval. Planted failure: the lines read from an
// installed plugin.
func TestInitsLinesAskNoPluginOfThisHost(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	w, root, f := projectInitWorldOf(t, tree, "")
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	ports := w.Ports()
	ports.Plugins = noPlugins{}
	ask := f.Releasing(t.Context(), ports, root, coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"standin", "unshipped"}, Ignore: ".gragas/state.json", Line: markedLine,
	})
	got, err := coreapi.ProjectWiringOf(t.Context(), ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	var placed bool
	for _, l := range got.Lines {
		placed = placed || l.Tool == "standin"
	}
	if !placed || len(got.Without) != 1 || got.Without[0] != "unshipped" || !strings.Contains(got.From, "no plugin was run") {
		t.Errorf("from %q, without %q, lines %+v; want standin's lines from the release", got.From, got.Without, got.Lines)
	}
}

// TestAPluginNotApprovedEndsNothingOfInitsLines: an installed plugin of a
// named tool that is not approved is not read, so the lines are made and no
// error asks for a yes. Planted failure: the tool's installed plugin opened.
func TestAPluginNotApprovedEndsNothingOfInitsLines(t *testing.T) {
	t.Parallel()
	w, root, f := placingWorld(t, placingRelease(t))
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	servedBy(w, root, "standin", "1.0.0", "standin").OpenErr = port.ErrNotApproved
	ask := f.Releasing(t.Context(), w.Ports(), root, coreapi.ProjectWiringAsk{Root: root, Tools: []string{"standin"}, Line: markedLine})
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
	if err != nil || !slices.ContainsFunc(got.Lines, func(l model.WiringLine) bool { return l.Tool == "standin" }) {
		t.Errorf("lines %+v, %v; want standin's lines and no error", got.Lines, err)
	}
}

// TestInitRefusesTwoVersionsOfOneToolsPlugin: the error names the tool and
// both versions, and no line is made.
func TestInitRefusesTwoVersionsOfOneToolsPlugin(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, `"version": "1.0.0"`, `"version": "1.1.0"`)
	for _, name := range []string{"plugin.json", "plugin.wasm"} {
		tree["plugins/standin/1.1.0/"+name] = tree["plugins/standin/1.0.0/"+name]
	}
	shipsPlugin(t, tree, "standin", places)
	w, root, f := projectInitWorldOf(t, tree, "")
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	ask := f.Releasing(t.Context(), w.Ports(), root, coreapi.ProjectWiringAsk{Root: root, Tools: []string{"standin"}, Line: markedLine})
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
	if err == nil || !strings.Contains(err.Error(), "plugin of standin, 1.0.0 and 1.1.0") || len(got.Lines) != 0 {
		t.Errorf("error %v, lines %+v", err, got.Lines)
	}
}

// TestInitSaysNothingOfAReleaseItCouldNotRead: with no manifest read, no tool
// is said to have no adapter.
func TestInitSaysNothingOfAReleaseItCouldNotRead(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: w.Seed("proj", nil), Tools: []string{"standin"}, Line: markedLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Without) != 0 {
		t.Errorf("without %q", got.Without)
	}
}

// TestInitPrintsTheRunLineTheApprovalShows: both come from one function, word
// for word; of a line with {build} and {table} the approval, which has no
// release, shows the two words as written, and init puts the release's in.
func TestInitPrintsTheRunLineTheApprovalShows(t *testing.T) {
	t.Parallel()
	const pkg, table = "@example/rules", "sha256:22"
	from := "node_modules"
	locate := &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	for name, command := range map[string]string{"plain": "{tool} run --staged", "a table": startingLine} {
		m := plugin.Tool{Tool: "alpha", ResolveFrom: &from, Locate: locate, Wiring: &plugin.Wiring{RunLine: &command}}
		w := porttest.NewWorld(t)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: w.Seed("proj", nil), Tools: []string{"alpha"}, Released: map[string]plugin.Tool{"alpha": m}, Line: markedLine,
			Package: func(plugin.LocateNpm) (string, error) { return pkg, nil }, Table: table,
		})
		if err != nil {
			t.Fatal(err)
		}
		var printed []string
		for _, l := range got.Lines {
			if l.Kind == model.WiringRun {
				printed = append(printed, l.Text)
			}
		}
		want := strings.NewReplacer("{build}", pkg, "{table}", table).Replace(coreapi.ApprovalLines(m)[0])
		if len(printed) != 1 || printed[0] != want {
			t.Errorf("%s: init prints %q, the approval's line filled is %q", name, printed, want)
		}
	}
}

// TestInitInstallsWithTheProjectsOwnPackageManager: the manifest's words are
// npm's, and the line is in the words of the manager the project's files name;
// two that disagree give no command, and the packages are named.
func TestInitInstallsWithTheProjectsOwnPackageManager(t *testing.T) {
	t.Parallel()
	m := plugin.Tool{Tool: "alpha", Wiring: &plugin.Wiring{Install: []string{"npm", "install", "--save-dev", "--save-exact", "alpha@1.0.0"}}}
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"nothing says": {nil, "npm install --save-dev --save-exact alpha@1.0.0"},
		"npm":          {map[string]string{"package-lock.json": "{}"}, "npm install --save-dev --save-exact alpha@1.0.0"},
		"pnpm":         {map[string]string{"pnpm-lock.yaml": ""}, "pnpm add --save-dev --save-exact alpha@1.0.0"},
		"pnpm workspace": {
			map[string]string{"pnpm-lock.yaml": "", "pnpm-workspace.yaml": ""},
			"pnpm add --save-dev --save-exact alpha@1.0.0 --workspace-root",
		},
		"yarn": {map[string]string{"yarn.lock": ""}, "yarn add --dev --exact alpha@1.0.0"},
		"yarn 1 workspaces": {
			map[string]string{"package.json": `{"packageManager":"yarn@1.22.22","workspaces":["a"]}`},
			"yarn add --dev --exact alpha@1.0.0 -W",
		},
		"yarn workspaces, no version": {map[string]string{"yarn.lock": "", "package.json": `{"workspaces":["a"]}`}, "by hand"},
		"bun":                         {map[string]string{"bun.lock": ""}, "bun add --dev --exact alpha@1.0.0"},
		"two locks":                   {map[string]string{"pnpm-lock.yaml": "", "yarn.lock": ""}, "by hand"},
		"lock against package.json":   {map[string]string{"yarn.lock": "", "package.json": `{"packageManager":"pnpm@9.0.0"}`}, "by hand"},
		"unknown":                     {map[string]string{"package.json": `{"packageManager":"other@1.0.0"}`}, "by hand"},
	} {
		w := porttest.NewWorld(t)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: w.Seed("proj", c.files), Tools: []string{"alpha"}, Released: map[string]plugin.Tool{"alpha": m}, Line: markedLine,
		})
		if err != nil {
			t.Fatal(err)
		}
		var installs []string
		for _, l := range got.Lines {
			if l.Kind == model.WiringInstall {
				installs = append(installs, l.Text)
			}
		}
		text := strings.Join(installs, "\n")
		if len(installs) != 1 || !strings.Contains(text, c.want) || (c.want == "by hand" && !strings.HasSuffix(text, ". Its packages are alpha@1.0.0")) {
			t.Errorf("%s: %q, want %q", name, installs, c.want)
		}
	}
}

// TestInitNamesTheShippedESLintPackagesInEveryManager: the words are read from the ESLint plugin's file. npm keeps
// them, pnpm's line leaves out npm's waiver of its peer check, and yarn and bun are told every package with its version.
func TestInitNamesTheShippedESLintPackagesInEveryManager(t *testing.T) {
	t.Parallel()
	// the one version the tree holds, whatever its number
	found, err := filepath.Glob("../../../plugins/eslint/*/plugin.yaml")
	if err != nil || len(found) != 1 {
		t.Fatalf("the ESLint plugin in the tree is %q, want one: %v", found, err)
	}
	data, err := os.ReadFile(found[0])
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ordered.ParseYAML(data)
	if err != nil {
		t.Fatal(err)
	}
	root, ok := doc.(*ordered.Map)
	if !ok || root.Sub("wiring") == nil {
		t.Fatal("the plugin has no wiring")
	}
	words := ordered.Strings(root.Sub("wiring").List("install"))
	var packages []string
	for _, w := range words {
		if strings.LastIndex(w, "@") > 0 {
			packages = append(packages, w)
		}
	}
	if len(packages) < 2 || !slices.Contains(words, "--legacy-peer-deps") {
		t.Fatalf("the plugin's words are %q", words)
	}
	all := strings.Join(packages, " ")
	named := ". Its packages are " + strings.Join(packages, ", ")
	m := plugin.Tool{Tool: "eslint", Wiring: &plugin.Wiring{Install: words}}
	for name, c := range map[string]struct {
		lock       string
		start, end string
		inWords    bool // the shell gets no line, as PowerShell and cmd do not
		later      bool
	}{
		"npm":  {lock: "package-lock.json", start: "npm install --save-dev --save-exact --legacy-peer-deps ", end: all, later: true},
		"pnpm": {lock: "pnpm-lock.yaml", start: "pnpm add --save-dev --save-exact ", end: all},
		"yarn": {lock: "yarn.lock", start: "install eslint by hand: ", end: named},
		"bun":  {lock: "bun.lock", start: "install eslint by hand: ", end: named},
		"npm in words": {
			lock: "package-lock.json", inWords: true, later: true,
			start: `run the program "npm" "install" `, end: "(the program, then its words), by hand",
		},
		"pnpm in words": {
			lock: "pnpm-lock.yaml", inWords: true,
			start: `run the program "pnpm" "add" `, end: "(the program, then its words), by hand",
		},
	} {
		line := markedLine
		if c.inWords {
			line = func(argv []string) (string, error) {
				if argv[0] == "npm" || argv[0] == "pnpm" {
					return "", model.ErrInWords
				}
				return markedLine(argv)
			}
		}
		w := porttest.NewWorld(t)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: w.Seed("proj", map[string]string{c.lock: "{}"}), Tools: []string{"eslint"}, Released: map[string]plugin.Tool{"eslint": m}, Line: line,
		})
		if err != nil {
			t.Fatal(err)
		}
		var installs []string
		var later bool
		for _, l := range got.Lines {
			if l.Kind == model.WiringInstall {
				installs = append(installs, l.Text)
				later = strings.Contains(l.Where, "Every later npm install in this project needs --legacy-peer-deps too")
			}
		}
		// only an install that holds the waiver says what follows from it
		if later != c.later {
			t.Errorf("%s: what a later install needs is said: %v", name, later)
		}
		// a line is marked, the words for a person are not
		var said string
		if len(installs) == 1 {
			said = strings.TrimSuffix(strings.TrimPrefix(installs[0], "line<"), ">")
		}
		if len(installs) != 1 || !strings.HasPrefix(said, c.start) || !strings.HasSuffix(said, c.end) {
			t.Errorf("%s: %q, want %q and then %q", name, installs, c.start, c.end)
		}
	}
}

// TestALockFileAtTheRepositoryRootCounts: a project below its repository's root with no lock file of its own takes the
// root's. npm keeps its line; another manager, or two, give the step by hand; the folder's own goes first; with no
// .git above, the folder alone counts.
func TestALockFileAtTheRepositoryRootCounts(t *testing.T) {
	t.Parallel()
	m := plugin.Tool{Tool: "alpha", Wiring: &plugin.Wiring{Install: []string{"npm", "install", "--save-dev", "alpha@1.0.0"}}}
	const npm = "npm install --save-dev alpha@1.0.0"
	for name, c := range map[string]struct {
		root, folder map[string]string
		want         []string
	}{
		"npm at the root":         {map[string]string{".git": "gitdir: elsewhere", "package-lock.json": "{}"}, nil, []string{npm}},
		"pnpm at the root":        {map[string]string{".git": "gitdir: elsewhere", "pnpm-lock.yaml": ""}, nil, []string{"by hand", "pnpm"}},
		"two at the root":         {map[string]string{".git": "gitdir: elsewhere", "package-lock.json": "{}", "yarn.lock": ""}, nil, []string{"by hand", "package-lock.json and yarn.lock"}},
		"the folder's goes first": {map[string]string{".git": "gitdir: elsewhere", "package-lock.json": "{}"}, map[string]string{"yarn.lock": ""}, []string{"yarn add --dev alpha@1.0.0"}},
		"no .git above":           {map[string]string{"pnpm-lock.yaml": ""}, nil, []string{npm}},
	} {
		w := porttest.NewWorld(t)
		w.Seed("repo", c.root)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: w.Seed("repo/web", c.folder), Tools: []string{"alpha"}, Released: map[string]plugin.Tool{"alpha": m}, Line: markedLine,
		})
		if err != nil {
			t.Fatal(err)
		}
		var installs []string
		for _, l := range got.Lines {
			if l.Kind == model.WiringInstall {
				installs = append(installs, l.Text)
			}
		}
		text := strings.Join(installs, "\n")
		for _, want := range c.want {
			if len(installs) != 1 || !strings.Contains(text, want) {
				t.Errorf("%s: %q, want %q", name, installs, want)
			}
		}
	}
}
