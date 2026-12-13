package coreapi_test

import (
	"context"
	"errors"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func allSchemas() []string {
	return []string{"v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/rule.schema.json", "v3/block.schema.json", "v3/sources.schema.json", "v3/decisions.schema.json", "v3/history.schema.json", "v3/common.schema.json"}
}

func applied(t *testing.T, c *coreapi.Change, ref *model.Refusal, err error) coreapi.Outcome {
	t.Helper()
	if err != nil || ref != nil {
		t.Fatalf("ref = %v, err = %v", ref, err)
	}
	return c.Apply(context.Background(), "")
}

// bundleMissingDecision is the rules a bundle reader decides are missing
// decision, from the bundle alone: with the governance's decision_required, each
// rule that is not retired and whose reasoning_decision is absent.
func bundleMissingDecision(doc mc.BundleDocument) []string {
	out := []string{}
	if !doc.Identity.Governance.DecisionRequired {
		return out
	}
	for _, r := range doc.Rules {
		if r.Status != mc.StatusRetired && (r.ReasoningDecision == nil || *r.ReasoningDecision == "") {
			out = append(out, string(r.ID))
		}
	}
	slices.Sort(out)
	return out
}

const (
	bundleSchemas = "../../host/assets/contract/schema/v2"
)

// cachedParent says whether the world's releases cache holds the parent's
// release.
func cachedParent(t *testing.T, w *porttest.World) bool {
	t.Helper()
	return cachedParentIn(t.Context(), t, w)
}

func changeAsk(root model.Root, cmd string) model.ChangeAsk {
	return model.ChangeAsk{Root: root, Command: cmd, Applies: cmd + " --apply", Who: testWho, Run: "run-1", Engine: "v0.0.0-test"}
}

// engineMissingDecision is the rules the engine lists as missing decision for
// the base fixture rulebook: the book as the format reads it, through Attend.
func engineMissingDecision(t *testing.T) []string {
	t.Helper()
	book := fixtureBook(t, fixtureBase)
	out := []string{}
	for _, it := range lifecycle.Attend(book, nil, "2026-11-22").Items {
		if it.Kind == model.AttentionNoDecision {
			out = append(out, string(it.Rule))
		}
	}
	slices.Sort(out)
	return out
}

// filesBelow is every file below dir, by slash path below it. It fails the test
// when it finds none, so a comparison over it never passes on nothing.
func filesBelow(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	base := os.DirFS(filepath.FromSlash(dir))
	err := fs.WalkDir(base, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(base, p)
		if err != nil {
			return err
		}
		out[p] = string(b)
		return nil
	})
	if err != nil || len(out) == 0 {
		t.Fatalf("%s: %d files, %v", dir, len(out), err)
	}
	return out
}

const (
	fixtureBase = "../../host/assets/fixture/base"
)

// fixtureBundleDoc is the contract's fixture bundle, read as a reader reads it.
func fixtureBundleDoc(t *testing.T) mc.BundleDocument {
	t.Helper()
	w := porttest.NewWorld(t)
	assets := map[string]string{}
	for name, body := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v2", name)] = body
	}
	w.SeedSchemas("v2/document-bundle.schema.json")
	w.SeedAssets(assets)
	data, err := os.ReadFile(filepath.FromSlash(fixtureBundle))
	if err != nil {
		t.Fatal(err)
	}
	p := w.Ports()
	doc, err := contract.ReadBundle(data, contract.Schemas{Check: p.Schema, Files: p.Assets})
	if err != nil {
		t.Fatalf("ReadBundle of the fixture bundle: %v", err)
	}
	return doc
}

// overlayIdentity is an overlay of fixture-parent 0.9.0, the pin the parent
// stand-in in testdata/parent answers, held to the content hash hash. The
// pin names no source, so the rulebook's name is its source.
func overlayIdentity(hash string) string {
	return `format: 3
name: house
version: 1.0.0
kind: overlay
licences:
  rules: CC-BY-4.0
language: en
extends:
  rulebook: fixture-parent
  version: 0.9.0
  content_hash: ` + hash + `
owners: [team-a]
`
}

// parentRelease is the tree of a release whose bundle is bundle, at the root
// of the tag; and the content hash that tree has, the fingerprint its
// maintainer gives.
func parentRelease(bundle string) (map[string]string, string) {
	files := map[string]string{coreapi.BundlePath: bundle}
	return files, porttest.TreeSum(files)
}

const (
	parentSource = "fixture-parent"
)

const (
	parentTag = "v0.9.0"
)

const presetRules = `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Wrap an error.
    strength: must
    status: proposed
    origin: authored
    sources:
      - ref: effective-go
        backs: rule
    pairs:
      - number: 1
        target: source
    bindings:
      - tool: lint-a
        target: source
        key: wrap-errors
        value: true
        severity: error
  - id: go.errors.2
    statement: Log an error once.
    strength: may
    status: proposed
    origin: authored
    sources:
      - ref: effective-go
        backs: rule
`

// presetWorldFiles is the world with more files in the repository.
func presetWorldFiles(t *testing.T, rules string, more map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w, root := presetWorldNoPlugin(t, rules, more)
	// lint-a is served by the stand-in, whose preset is the one file
	// standin.conf: release 1 has no adapter to write it.
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = "lint-a"
	p.Facts.Extends = true
	p.Facts.Preset = &plugin.ManifestPreset{Path: "standin.conf", Mark: true}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
	return w, root
}

// presetWorldNoPlugin is that world with no plugin installed at all.
func presetWorldNoPlugin(t *testing.T, rules string, more map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	files := map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure,
		"book/language/go/rules/errors.yaml": rules, "book/sources.yaml": promoteSources,
	}
	maps.Copy(files, more)
	root := w.Seed("repo", files)
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	return w, root
}

const promoteSources = "format: 3\nsources:\n  - slug: effective-go\n    kind: guide\n    title: Effective Go\n    locator: https://go.dev/doc/effective_go\n"

func promoteWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	root := w.Seed("repo", map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure,
		"book/language/go/rules/errors.yaml": promoteRules, "book/sources.yaml": promoteSources,
	})
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	return w, root
}

func read(t *testing.T, w *porttest.World, root model.Root, p string) string {
	t.Helper()
	b, err := w.Ports().Tree.Read(root, p)
	if err != nil {
		return ""
	}
	return string(b)
}

// realContractSchemas are the contract's schema files as the Assets port
// holds them; ReadBundle reads its deprecations from them.
func realContractSchemas(t *testing.T) map[string]string {
	t.Helper()
	const dir = "../../host/assets/contract/schema/v2"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		b, err := os.ReadFile(path.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[contract.SchemaDir+"/v2/"+e.Name()] = string(b)
	}
	return out
}

const (
	releasesCache = "/cache/releases"
)

const ruleGuide = "# Go\n\n```gragas\nanchor: layout\nrules:\n  - id: go.layout.1\n    statement: Keep a package small.\n    strength: should\n    status: proposed\n    origin: authored\n```\n"

const ruleStructure = `format: 3
layers:
  - slug: language
    name: Language
    parts:
      - slug: go
        name: Go
        concerns:
          - slug: errors
            name: Errors
          - slug: layout
            name: Layout
kinds: []
`

func ruleWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	root := w.Seed("repo", map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure,
		"book/language/go/rules/errors.yaml": bookRules, "book/language/go/guide.md": ruleGuide,
	})
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	return w, root
}

// runTwo is the ask of a second run: a run id names one run.
func runTwo(a model.ChangeAsk) model.ChangeAsk { a.Run = "run-2"; return a }

func someEntry(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true}}}, nil
}

// standIn is the bytes of the parent stand-in.
func standIn(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/parent/bundle.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// standInHash is the content hash of the parent stand-in's release.
func standInHash(t *testing.T) string {
	t.Helper()
	_, h := parentRelease(standIn(t))
	return h
}

// testWho is what a test's change names as who made it, as the command tree
// hands in a command's path.
const testWho = "gragas test"

// cachedParentIn is cachedParent under the context of a test that holds one.
func cachedParentIn(ctx context.Context, t *testing.T, w *porttest.World) bool {
	t.Helper()
	_, err := cachedRoot(ctx, w.Ports().Medium, parentSource, parentTag)
	if errors.Is(err, port.ErrNotFetched) {
		return false
	} else if err != nil {
		t.Fatal(err)
	}
	return true
}

const (
	fixtureBundle = "../../host/assets/contract/fixture/bundle.json"
)

const promoteRules = `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Wrap an error.
    strength: must
    status: proposed
    origin: authored
    sources:
      - ref: effective-go
        backs: rule
    pairs:
      - number: 1
        target: source
  - id: go.errors.2
    statement: Log an error once.
    strength: may
    status: proposed
    origin: authored
    sources:
      - ref: effective-go
        backs: rule
  - id: go.errors.3
    statement: Return an error.
    strength: must
    status: proposed
    origin: authored
    sources:
      - ref: effective-go
        backs: rule
`
