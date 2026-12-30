package coreapi_test

import (
	"context"
	"encoding/json"
	"errors"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"testing"
	"time"
)

func allSchemas() []string {
	return []string{"v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/rule.schema.json", "v3/block.schema.json", "v3/sources.schema.json", "v3/decisions.schema.json", "v3/history.schema.json", "v3/defs.schema.json"}
}

const (
	bundleSchemas = "../../host/assets/contract/schema/v3"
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

// overlayIdentity is an overlay of fixture-parent 0.9.0, the pin the parent
// stand-in in testdata/parent answers, held to the content hash hash. The
// pin names no source, so the rulebook's name is its source.
func overlayIdentity(hash string) model.RulebookIdentity {
	id := statedBook().Identity
	id.Name, id.Kind = "house", model.KindOverlay
	id.Extends = &model.Extends{Rulebook: "fixture-parent", Version: "0.9.0", ContentHash: model.Digest(hash)}
	return id
}

// overlayFiles is the overlay held to hash, its one rule go.errors.1, changed
// by edit, as its table files.
func overlayFiles(hash string, edit ...func(*model.Book)) map[string]string {
	return tableBook("", append([]func(*model.Book){func(b *model.Book) {
		b.Identity, b.Structure = overlayIdentity(hash), twoConcerns()
	}}, edit...)...)
}

// releaseJSON is the rulebook.json of a stand-in release of the book written
// as JSON in book: the head a release is read by, and book as it stands. Text
// that names no rulebook is the file as it stands.
func releaseJSON(book string) string {
	var b struct {
		Identity struct{ Name, Version string }
	}
	if json.Unmarshal([]byte(book), &b) != nil || b.Identity.Name == "" {
		return book
	}
	name, _ := json.Marshal(b.Identity.Name)
	version, _ := json.Marshal(b.Identity.Version)
	return `{"contract":3,"name":` + string(name) + `,"version":` + string(version) + `,"book":` + book + "}\n"
}

// parentRelease is the tree of a release whose rulebook.json holds book, at
// the root of the tag; and the content hash that tree has, the fingerprint its
// maintainer gives. A world reads it after readStandIns.
func parentRelease(book string) (map[string]string, string) {
	files := map[string]string{format.RulebookFile: releaseJSON(book)}
	return files, porttest.TreeSum(files)
}

const (
	parentSource = "fixture-parent"
)

const (
	parentTag = "v0.9.0"
)

// presetRules are go.errors.1, a must bound by lint-a, and go.errors.2, a may,
// both proposed.
func presetRules() []model.Rule {
	cited := func() []model.Citation { return []model.Citation{{Ref: "effective-go", Backs: model.BacksStatement}} }
	return []model.Rule{
		{
			ID: "go.errors.1", Statement: "Wrap an error.", Strength: model.Must, Status: model.Proposed, Origin: model.Authored, Sources: cited(),
			Pairs:    []model.Pair{{Number: 1, Target: model.TargetSource}},
			Bindings: []model.Binding{{Tool: "lint-a", Target: model.TargetSource, Key: "wrap-errors", Value: true, Severity: model.SeverityError}},
		},
		{ID: "go.errors.2", Statement: "Log an error once.", Strength: model.May, Status: model.Proposed, Origin: model.Authored, Sources: cited()},
	}
}

// presetBookFiles is the preset world's book of rules under book/, changed by
// edit, as its table files.
func presetBookFiles(rules []model.Rule, edit ...func(*model.Book)) map[string]string {
	return tableBook("book/", append([]func(*model.Book){func(b *model.Book) {
		b.Structure, b.Sources, b.Rules = twoConcerns(), promotedSources(), rules
	}}, edit...)...)
}

// presetWorldFiles is the world with more files in the repository.
func presetWorldFiles(t *testing.T, rules []model.Rule, more map[string]string, edit ...func(*model.Book)) (*porttest.World, model.Root) {
	t.Helper()
	w, root := presetWorldNoPlugin(t, rules, more, edit...)
	// lint-a is served by the stand-in, whose preset is the one file
	// standin.conf: release 1 has no adapter to write it.
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = "lint-a"
	p.Facts.Extends = true
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
	return w, root
}

// presetWorldNoPlugin is that world with no plugin installed at all.
func presetWorldNoPlugin(t *testing.T, rules []model.Rule, more map[string]string, edit ...func(*model.Book)) (*porttest.World, model.Root) {
	t.Helper()
	w := tableWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	files := presetBookFiles(rules, edit...)
	maps.Copy(files, more)
	root := w.Seed("repo", files)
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
// holds them.
func realContractSchemas(t *testing.T) map[string]string {
	t.Helper()
	const dir = "../../host/assets/contract/schema/v3"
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
		out[contract.SchemaDir+"/v3/"+e.Name()] = string(b)
	}
	return out
}

const (
	releasesCache = "/cache/releases"
)

const ruleGuide = "# Go\n\n```gragas\nanchor: layout\nrules:\n  - id: go.layout.1\n    statement: Keep a package small.\n    strength: should\n    status: proposed\n    origin: authored\n```\n"

func ruleWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w := tableWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	files := tableBook("book/", func(b *model.Book) { b.Structure = twoConcerns() })
	files["book/language/go/guide.md"] = ruleGuide
	root := w.Seed("repo", files)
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
	b, err := os.ReadFile(parentBook)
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

// bookText is book as a stand-in release's rulebook.json holds it.
func bookText(t *testing.T, book model.Book) string {
	t.Helper()
	data, err := json.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// standInBook is the parent stand-in's book.
func standInBook(t *testing.T) model.Book {
	t.Helper()
	var book model.Book
	if err := json.Unmarshal([]byte(standIn(t)), &book); err != nil {
		t.Fatal(err)
	}
	return book
}

// readStandIns has w load a stand-in release as the book it holds.
func readStandIns(w *porttest.World) {
	w.ReadBooks(format.LoadQueries(), bookIn)
}

// releasePin is a project pinned to a release whose copy was fetched into
// the releases cache: the fixture's book, edited by edit, with each file of
// more, and no rule file at all.
func releasePin(t *testing.T, edit func(*model.Book), more map[string]string) (*porttest.World, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	return releasePinFrom(t, parentSource, edit, more)
}

// leftOut is the text of a file that releasePinFrom takes out of the release.
// One without its rulebook.json is placed in the cache as gragas fetch places
// it, by its sum alone.
const leftOut = "\x00left out"

// releasePinFrom is releasePin with the release fetched from source.
func releasePinFrom(t *testing.T, source string, edit func(*model.Book), more map[string]string) (*porttest.World, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	book := releasedBook(t)
	edit(&book)
	tag := map[string]string{format.RulebookFile: releaseJSON(bookText(t, book))}
	maps.Copy(tag, more)
	maps.DeleteFunc(tag, func(_, text string) bool { return text == leftOut })
	hash := porttest.TreeSum(tag)
	w := porttest.NewWorld(t)
	readStandIns(w)
	w.ReadTables(coreapi.LoadQueries())
	w.SeedSchemas("v3/identity.schema.json")
	assets := map[string]string{}
	for name, body := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v3", name)] = body
	}
	w.SeedAssets(assets)
	w.Seed(releasesCache, nil)
	w.SeedRelease(source, parentTag, tag)
	var copied model.Root
	var err error
	if _, built := tag[format.RulebookFile]; built {
		var got release.Fetched
		got, err = release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache, release.Want{Source: source, Version: "0.9.0", ContentHash: hash}, nil)
		copied = got.Root
	} else {
		copied, err = releasedRoot(t.Context(), w.Ports().Medium, source, parentTag)
	}
	if err != nil {
		t.Fatalf("Fetch the release: %v", err)
	}
	root := w.Seed("/proj", map[string]string{})
	l := project.Loaded{Root: root, Rulebook: copied, PinPath: ".gragas/pin.json",
		Pin:     model.Pin{Rulebook: "example", Source: source, Version: "0.9.0", Format: 1},
		Records: project.Records{Lock: &model.LockRecord{Release: "example", Version: "0.9.0", Fingerprint: hash}}}
	return w, l, coreapi.ProjectAsk{Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}}
}
