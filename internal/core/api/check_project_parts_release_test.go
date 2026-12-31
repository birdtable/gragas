package coreapi_test

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// linterRelease is a release whose one rule golangci-lint holds, a tool of the
// go part, with that tool's plugin, and the check of a project pinned to it
// that has no plugin installed.
func linterRelease(t *testing.T, part string, files map[string]string) model.ProjectCheck {
	t.Helper()
	w, l, a := linterPinned(t, part, files, false)
	out, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// releaseShape is how a release of linterPinned differs: the tool the rule is
// bound to, one of no part with no folder in the release, and files it
// ships besides.
type releaseShape struct {
	bound  string
	beside map[string]string
	// tag, where set, is given the release's files
	tag *map[string]string
}

// linterPinned is that release, the project pinned to it and what a check of it
// is asked. With prose, a second rule is held by vale, which the release ships
// no plugin for.
func linterPinned(t *testing.T, part string, files map[string]string, prose bool, shape ...releaseShape) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	const tool = "golangci-lint"
	sh := releaseShape{bound: tool}
	for _, s := range shape {
		if s.bound != "" {
			sh.bound = s.bound
		}
		sh.beside, sh.tag = s.beside, s.tag
	}
	// a rule is in scope by the part its ID names, so the rules are of base,
	// which the project pins beside its own part
	const held, byProse = "base.errors.1", "base.naming.1"
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", tool, "errcheck")), files, "base", part)
	doc := releasedBook(t)
	parentless(&doc)
	ruleAt := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == held })
	if ruleAt < 0 || len(doc.Rules[ruleAt].Bindings) == 0 {
		t.Fatal("the fixture book binds nothing of " + held)
	}
	b := doc.Rules[ruleAt].Bindings[0]
	b.Tool, b.Key, b.Rung = sh.bound, "errcheck", 1
	b.Value, b.Options = map[string]any{}, map[string]any{}
	for i := range doc.Rules {
		doc.Rules[i].Bindings = nil
	}
	doc.Rules[ruleAt].Bindings, doc.Rules[ruleAt].Scope = []model.Binding{b}, nil
	// the release has the part a TypeScript project's pin names
	layer := &doc.Structure.Layers[len(doc.Structure.Layers)-1]
	ts := layer.Parts[0]
	ts.Slug, ts.Name = "ts", "ts"
	layer.Parts = append(layer.Parts, ts)
	if part == "supply" {
		also := ts
		also.Slug, also.Name = part, part
		layer.Parts = append(layer.Parts, also)
	}
	if prose {
		other := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == byProse })
		if other < 0 {
			t.Fatal("the fixture book holds no " + byProse)
		}
		p := b
		p.Tool, p.Key = "vale", "Base.Words"
		doc.Rules[other].Bindings, doc.Rules[other].Scope = []model.Binding{p}, nil
	}
	mod := "\x00asm\x01\x00\x00\x00"
	folder := "plugins/" + tool + "/1.0.0/"
	tag := map[string]string{
		format.RulebookFile:    releaseJSON(bookText(t, doc)),
		folder + "plugin.wasm": mod,
		folder + "plugin.json": `{"contract": 4, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "1.0.0", "tool": "` + tool +
			`", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries"], "delivery": "place", "extends": false, "place": ["standin.conf"], ` +
			`"setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "warning": false, "config": {"files": [".golangci.yml"], "beside": ["package.json"]}, ` +
			`"programs": [{"id": "` + tool + `", "path": "bin/x", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n",
		"presets/" + tool + "/standin.conf": "lines\n",
	}
	maps.Copy(tag, sh.beside)
	hash := porttest.TreeSum(tag)
	if sh.tag != nil {
		*sh.tag = tag
	}
	linterBooks(w.World, sh.bound)
	w.SeedSchemas("v3/identity.schema.json")
	assets := map[string]string{}
	for name, content := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v3", name)] = content
	}
	w.SeedAssets(assets)
	w.Seed(releasesCache, nil)
	w.SeedRelease(parentSource, parentTag, tag)
	got, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache,
		release.Want{Source: parentSource, Version: "0.9.0", ContentHash: hash}, nil)
	if err != nil {
		t.Fatalf("Fetch the release: %v", err)
	}
	l.Rulebook = got.Root
	l.Pin.Source, l.Pin.Version = parentSource, "0.9.0"
	l.Records.Lock = &model.LockRecord{Rulebooks: []model.LockRulebook{{Release: l.Pin.Rulebook, Version: "0.9.0", Fingerprint: hash}}}
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	ports := w.Ports()
	a := asked()
	a.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: ports.Schema}
	// the files are listed from the index: with no history, what a unit shows
	// is not known and no tool is of other parts
	w.SeedRepo(l.Root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: files}}})
	a.OpenHistory = func() (port.History, error) { return ports.History, nil }
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: &scriptedSandbox{level: model.Isolated},
		FileJournal: ports.FileJournal, Clock: &tickingClock{}, Root: l.Root, Command: "check", Engine: "v0.0.0-test"}
	return w, l, a
}

// linterBooks makes w read a book whose golangci-lint, and the tools bound and
// more, are of the go part, which a go.mod shows.
func linterBooks(w *porttest.World, bound string, more ...string) {
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.ToolParts = map[string][]string{"golangci-lint": {"go"}, bound: {"go"}}
		for _, tool := range more {
			book.ToolParts[tool] = []string{"go"}
		}
		book.Signs = []model.Sign{{Dimension: "part", Tag: "go", Pattern: "go.mod"}}
		return book, ok
	})
}

// TestAProjectOfOtherPartsNeedsNoPluginOfAToolItDoesNotUse: the release names
// the config files of a tool whose plugin is not installed, so a TypeScript
// project with none of them and no sign of Go has that tool's rule counted.
// Planted failures: the missing plugin ends the run, or a config or a sign
// that is there is passed over.
func TestAProjectOfOtherPartsNeedsNoPluginOfAToolItDoesNotUse(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		part    string
		files   map[string]string
		counted bool
	}{
		"nothing of Go there":   {part: "ts", files: map[string]string{"a.ts": "x\n"}, counted: true},
		"a config is there":     {part: "ts", files: map[string]string{".golangci.yml": "version: \"2\"\n"}},
		"a sign is there":       {part: "ts", files: map[string]string{"go.mod": "module x\n"}},
		"a tool of the project": {part: "go", files: map[string]string{"go.mod": "module x\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := linterRelease(t, c.part, c.files)
			counted, left := 0, 0
			for _, r := range got.NotChecked {
				if r.Tool != "golangci-lint" && !strings.Contains(r.Msg, "golangci-lint") {
					continue
				}
				if r.Left != nil && strings.Contains(r.Msg, "is for this project's parts") {
					counted++
				} else {
					left++
				}
			}
			if c.counted && (counted != 1 || left != 0 || got.Word() == model.NotReady) {
				t.Errorf("want the rule counted and no other row, ends %s: %+v", got.Word(), got.NotChecked)
			}
			if !c.counted && (counted != 0 || left == 0 || got.Word() != model.NotReady) {
				t.Errorf("want the run not ready, ends %s: %+v", got.Word(), got.NotChecked)
			}
		})
	}
}

// TestAToolOfOtherPartsIsNotAskedForTheCopyItsLineRuns: the release ships a
// tool of Go whose CI line starts a file of the installed release, and no plugin
// of it is installed. A TypeScript project that shows nothing of Go is stopped
// for the copy only where its CI starts the line; one that has the tool's config
// or a sign of Go, and a Go project, are stopped with the line and without.
//
// Risk: a project fails for a plugin of a language it does not have, or starts a
// file nothing held since its language is another. Planted: the tools of other
// parts asked for with those in play loses the first row; ofOthers taken out of
// check the second; and every tool taken for one of other parts the rows after.
func TestAToolOfOtherPartsIsNotAskedForTheCopyItsLineRuns(t *testing.T) {
	t.Parallel()
	const tool = "golangci-lint"
	const folder = "plugins/" + tool + "/1.0.0/"
	// the line of a plugin with a setting carries the setting's words
	setting := " --config " + project.PlaceFile{Tool: tool, Name: "standin.conf"}.Path()
	manifest := strings.Replace(coreapi.TabledManifest(tool), "--table {table}", "--table {table}"+setting, 1)
	ships := withChecks(t, map[string]string{
		folder + "plugin.json": manifest, folder + "plugin.wasm": "module",
		"package.json": installedFiles("1.0.0")["package.json"],
	}, bookCheck{name: "no-dots", publisher: "alex", text: "// a check\n"})
	shape := releaseShape{beside: ships}
	flow := "on: [push]\npermissions:\n  contents: read\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check\n" +
		"      - run: runner " + installedAt + "/checks/start.x --table " + digest.Prefixed([]byte(ships["checkers.jsonl"])) + setting + "\n"
	for name, c := range map[string]struct {
		part, file, text string
		line             bool
		want             int
	}{
		"nothing of Go there":              {part: "ts", file: "a.ts", text: "x\n"},
		"nothing of Go but the line in CI": {part: "ts", file: "a.ts", text: "x\n", line: true, want: 1},
		"a config is there":                {part: "ts", file: "b.json", text: "{}\n", want: 1},
		"a config and the line":            {part: "ts", file: "b.json", text: "{}\n", line: true, want: 1},
		"a sign is there":                  {part: "ts", file: "go.mod", text: "module x\n", want: 1},
		"a sign and the line":              {part: "ts", file: "go.mod", text: "module x\n", line: true, want: 1},
		"a Go project":                     {part: "go", file: "go.mod", text: "module x\n", want: 1},
		"a Go project with the line":       {part: "go", file: "go.mod", text: "module x\n", line: true, want: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{c.file: c.text}
			if c.line {
				files[".github/workflows/ci.yml"] = flow
			}
			w, l, a := linterPinned(t, c.part, files, false, shape)
			a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			f := ofKind(got, model.GateReleaseNotHeld)
			if len(f) != c.want || c.want == 1 && !f[0].Fails() {
				t.Errorf("findings = %+v, want %d that the release was not held", f, c.want)
			}
		})
	}
}

// TestAToolOfAnotherPartThatNothingReadsHasOnlyTheCountedRow: a tool with no
// reader and no plugin in the release is of Go, and a TypeScript project that
// shows nothing of Go is told once that its rule is of another part.
// Planted failures: a row that asks the project to act on the tool, or the
// rule dropped where a part or a sign of Go is there.
func TestAToolOfAnotherPartThatNothingReadsHasOnlyTheCountedRow(t *testing.T) {
	t.Parallel()
	const tool = "govulncheck"
	for name, c := range map[string]struct {
		part    string
		files   map[string]string
		counted bool
	}{
		"nothing of Go there":   {part: "ts", files: map[string]string{"a.ts": "x\n"}, counted: true},
		"a sign is there":       {part: "ts", files: map[string]string{"go.mod": "module x\n"}},
		"a tool of the project": {part: "go", files: map[string]string{"go.mod": "module x\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := linterPinned(t, c.part, c.files, false, releaseShape{bound: tool})
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			counted, left := 0, 0
			for _, r := range got.NotChecked {
				if r.Tool != tool && !strings.Contains(r.Msg, tool) {
					continue
				}
				if r.Left != nil && r.Left.OtherParts {
					counted++
				} else {
					left++
				}
			}
			if c.counted && (counted != 1 || left != 0) {
				t.Errorf("want the one counted row: %+v", got.NotChecked)
			}
			if !c.counted && (counted != 0 || left == 0) {
				t.Errorf("want the tool asked for: %+v", got.NotChecked)
			}
		})
	}
}

// Risk: a plugin a person installed does not open and check says nothing of it,
// since its tool is of parts the project does not have.
func TestCheckKeepsTheRowOfAnInstalledPluginThatDoesNotOpen(t *testing.T) {
	t.Parallel()
	for name, manifest := range map[string][]byte{
		"its manifest names its tool": listManifest("aaa", "1.0.0"),
		"its manifest is not read":    []byte("{"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := linterPinned(t, "ts", map[string]string{"index.ts": "export {};\n"}, false, releaseShape{bound: "standin"})
			servedBy(w.World, l.Root, "aaa", "1.0.0", "standin")
			ports := w.Ports()
			var b porttest.Bundles
			b.Put(string(l.Root), model.PluginRef{Name: "aaa", Version: "1.0.0"}, manifest, listWasm())
			ports.Bundles = &b
			a.Plugins.Plugins = failsOpen{ports.Plugins, map[string]error{"aaa": port.ErrContract}}
			got, err := coreapi.CheckProjectLoaded(t.Context(), ports, l, a)
			if err != nil {
				t.Fatalf("check failed: %v", err)
			}
			row, ok := rowOf(got, "standin")
			if !ok || !strings.Contains(row.Msg, "aaa 1.0.0") {
				t.Errorf("rows = %+v, want one of standin that names the plugin", got.NotChecked)
			}
		})
	}
}

// Risk: the rows that name the plugins which did not open are all of parts the
// project does not have, so they are dropped and a plugin goes unnamed.
func TestCheckNamesAnUnopenedPluginNoRuleBinds(t *testing.T) {
	t.Parallel()
	w, l, a := linterPinned(t, "ts", map[string]string{"index.ts": "export {};\n"}, false, releaseShape{bound: "govulncheck"})
	servedBy(w.World, l.Root, "aaa", "1.0.0", "standin")
	servedBy(w.World, l.Root, "bbb", "1.0.0", "standin")
	ports := w.Ports()
	var b porttest.Bundles
	for _, name := range []string{"aaa", "bbb"} {
		b.Put(string(l.Root), model.PluginRef{Name: name, Version: "1.0.0"}, listManifest(name, "1.0.0"), listWasm())
	}
	ports.Bundles = &b
	a.Plugins.Plugins = failsOpen{ports.Plugins, map[string]error{"aaa": port.ErrContract, "bbb": port.ErrDigest}}
	got, err := coreapi.CheckProjectLoaded(t.Context(), ports, l, a)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	for _, name := range []string{"aaa 1.0.0", "bbb 1.0.0"} {
		if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return n.Contract && strings.Contains(n.Msg, name) }) {
			t.Errorf("rows = %+v, want one that ends the run and names %s", got.NotChecked, name)
		}
	}
}
