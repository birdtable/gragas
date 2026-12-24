package coreapi_test

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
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
		sh.beside = s.beside
	}
	// a rule is in scope by the part its ID names, so the rules are of base,
	// which the project pins beside its own part
	const held, byProse = "base.errors.1", "base.naming.1"
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", tool, "errcheck")), files, "base", part)
	doc := fixtureBundleDoc(t)
	parentless(&doc)
	at := slices.IndexFunc(doc.Bindings, func(b mc.Binding) bool { return b.Rule == held })
	ruleAt := slices.IndexFunc(doc.Rules, func(r mc.Rule) bool { return r.ID == held })
	if at < 0 || ruleAt < 0 {
		t.Fatal("the fixture bundle binds nothing of " + held)
	}
	b := doc.Bindings[at]
	b.Tool, b.Key, b.Rung, b.Proof = mc.Text(sh.bound), "errcheck", 1, nil
	b.Value, b.Options = canon.Object{}, canon.Object{}
	doc.Bindings = []mc.Binding{b}
	doc.Rules[ruleAt].Scope = nil
	// the release has the part a TypeScript project's pin names
	ts := doc.Structure.Parts[0]
	ts.Slug, ts.Name = "ts", "ts"
	doc.Structure.Parts = append(doc.Structure.Parts, ts)
	if prose {
		other := slices.IndexFunc(doc.Rules, func(r mc.Rule) bool { return r.ID == byProse })
		if other < 0 {
			t.Fatal("the fixture bundle holds no " + byProse)
		}
		doc.Rules[other].Scope = nil
		p := b
		p.Rule, p.Tool, p.Key = byProse, "vale", "Base.Words"
		doc.Bindings = append(doc.Bindings, p)
		slices.SortFunc(doc.Bindings, func(x, y mc.Binding) int { return strings.Compare(string(x.Rule), string(y.Rule)) })
	}
	data, err := contract.Encode(contract.Bundle, doc)
	if err != nil {
		t.Fatalf("Encode the document: %v", err)
	}
	mod := "\x00asm\x01\x00\x00\x00"
	folder := "plugins/" + tool + "/1.0.0/"
	tag := map[string]string{
		format.RulebookFile:    releaseJSON(string(data)),
		folder + "plugin.wasm": mod,
		folder + "plugin.json": `{"contract": 3, "needs": [], "kind": "tool", "name": "` + tool + `", "version": "1.0.0", "tool": "` + tool +
			`", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries"], "delivery": "place", "extends": false, "place": ["standin.conf"], ` +
			`"setting": {"file": "standin.conf", "argv": ["--config", "{file}"]}, "warning": false, "config": {"files": [".golangci.yml"], "beside": ["package.json"]}, ` +
			`"programs": [{"id": "` + tool + `", "path": "bin/x", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n",
		"presets/" + tool + "/standin.conf": "lines\n",
	}
	maps.Copy(tag, sh.beside)
	hash := porttest.TreeSum(tag)
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := docBook(data)
		book.ToolParts = map[string][]string{tool: {"go"}}
		book.Signs = []model.Sign{{Part: "go", Pattern: "go.mod"}}
		return book, ok
	})
	w.SeedSchemas("v3/document-bundle.schema.json", "v3/identity.schema.json")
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
	l.Pin.Source, l.Pin.Version, l.Pin.ContentHash = parentSource, "0.9.0", hash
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
