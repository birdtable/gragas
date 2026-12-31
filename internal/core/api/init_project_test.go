package coreapi_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// projectInitWorld is an empty project folder and a source that holds the
// release 0.9.0 with bundle, and the form that follows it at the hash the
// maintainer gives.
func projectInitWorld(t *testing.T, bundle string) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	tag, _ := parentRelease(bundle)
	return projectInitWorldOf(t, tag, "")
}

// followed is the stand-in bundle, which states no part, with the parts base and
// std for a project to follow.
func followed(t *testing.T) string {
	t.Helper()
	return bookText(t, followedBook(t))
}

// followedBook is followed before it is written.
func followedBook(t *testing.T) model.Book {
	t.Helper()
	book := standInBook(t)
	book.Structure.Layers = []model.Layer{{Slug: "base", Name: "Base", Parts: []model.Part{{Slug: "base", Name: "Base"}, {Slug: "std", Name: "Standard"}}}}
	return book
}

// projectInitWorldOf is projectInitWorld over the release tree given, whose
// tag is annotated with the message a release has and names commit ("" for the
// one the fake names). The form's content hash is the tree's fingerprint.
func projectInitWorldOf(t *testing.T, tree map[string]string, commit string) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/history.schema.json")
	readStandIns(w)
	w.SeedAssets(realContractSchemas(t))
	w.Instant(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))
	w.Seed(releasesCache, nil)
	hash := w.SeedAnnotatedRelease(bookFrom, "v0.9.0", "fixture-parent", tree)
	if commit != "" {
		w.SeedTag(bookFrom, "v0.9.0", commit, porttest.TagMessage("fixture-parent", "0.9.0", hash))
	}
	// a source with a default branch, which holds no withdrawn list
	w.CommitTip(bookFrom, "README.md", "a rulebook\n")
	root := w.Seed("proj", map[string]string{})
	return w, root, coreapi.ProjectInit{Rulebook: "fixture-parent", Source: bookFrom, Version: "0.9.0", ContentHash: hash, Parts: []string{"base"}}
}

func newProjectInit(t *testing.T, w *porttest.World, root model.Root, f coreapi.ProjectInit, fetch bool) *coreapi.Change {
	t.Helper()
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: fetch}
	l := coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}
	// a run id names one run: a second command of one project takes the next
	runs, _ := w.Ports().FileJournal.Runs(root)
	c, err := coreapi.InitProject(w.Ports(), root, f, l, "run-"+strconv.Itoa(len(runs)+1), "v0.0.0-test")
	if err != nil {
		t.Fatalf("InitProject: %v", err)
	}
	return c
}

// TestProjectInitWritesThePinTheStateTheLockAndItsYesInTheHistoryAndNothingElse:
// over a release the source holds, a yes writes the pin, the state file and
// the lock, the lock naming the release and the digest of its bundle and
// holding no yes, and appends the yes to the project's history as its first
// line: who, when, the plan that was accepted and the command. The folder
// holds no other file than those four and the two files for git.
// Planted failure: a file written outside them, a yes in the lock, or a
// history without the plan's line.
func TestProjectInitWritesThePinTheStateTheLockAndItsYesInTheHistoryAndNothingElse(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done || out.Nothing {
		t.Fatalf("outcome = %+v", out)
	}
	pin, ok := w.File(root, ".gragas/pin.json")
	if !ok {
		t.Fatal("no pin written")
	}
	got, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(pin))
	if err != nil || got.Rulebook != "fixture-parent" || got.Version != "0.9.0" || !slices.Equal(got.Tags, []string{"part:base"}) {
		t.Errorf("the pin written = %+v, %v", got, err)
	}
	lockText, _ := w.File(root, ".gragas/lock.json")
	lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(lockText))
	if err != nil {
		t.Fatalf("the lock written does not read: %v", err)
	}
	if lock.First().Version != "0.9.0" || lock.First().Release != "fixture-parent" || !slices.ContainsFunc(lock.First().Files, func(f model.LockFile) bool {
		return f.Path == format.RulebookFile && f.Digest == digest.Prefix+digest.Hex([]byte(releaseJSON(followed(t))))
	}) {
		t.Errorf("the lock names %s %s and files %+v", lock.First().Release, lock.First().Version, lock.First().Files)
	}
	if strings.Contains(lockText, "accepted") {
		t.Errorf("the lock holds a yes:\n%s", lockText)
	}
	history, _ := w.File(root, ".gragas/history.jsonl")
	var yes struct {
		Format, Number                         int
		Previous                               *string
		Kind, Entity, Who, When, Plan, Command string
	}
	if strings.Count(history, "\n") != 1 || json.Unmarshal([]byte(history), &yes) != nil {
		t.Fatalf("the project's history holds %q, want one line", history)
	}
	if yes.Plan != string(out.Plan.Digest) || yes.When != "2026-12-08T10:00:00Z" || yes.Command != "gragas init --kind project" ||
		yes.Kind != "init" || yes.Entity != "release:fixture-parent@0.9.0" || yes.Number != 1 || yes.Previous != nil || yes.Who == "" {
		t.Errorf("the yes recorded = %+v, want the plan %s", yes, out.Plan.Digest)
	}
	if _, ok := w.File(root, ".gragas/state.json"); !ok {
		t.Error("no state file written")
	}
	for _, p := range filesOf(t, w, root) {
		if !slices.Contains([]string{".gragas/.gitattributes", ".gragas/baseline.jsonl", ".gragas/.gitignore", ".gragas/pin.json", ".gragas/lock.json", ".gragas/state.json", ".gragas/history.jsonl"}, p) {
			t.Errorf("init wrote %s, which the plan does not name", p)
		}
	}
}

// TestProjectInitAPlanFetchesNothingAndWritesNothing: a run without --apply
// over a release the cache does not hold ends in the fetch it would make, and
// leaves the folder as it was.
func TestProjectInitAPlanFetchesNothingAndWritesNothing(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	out, _ := newProjectInit(t, w, root, f, false).Preview(t.Context())
	if out.Word == model.Done || out.Cause == nil || !strings.Contains(out.Cause.Error(), "fetches nothing") {
		t.Errorf("preview = %+v, want it to say it fetches nothing", out)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("a plan wrote %v", got)
	}
}

// TestProjectInitTwiceIsDoneWithNothingToDo: a second run over the files the
// first wrote ends done with nothing to change, and the lock is as it was.
// Files that are there and say something else are refused as already there,
// and nothing is changed. The history is the record of yeses, not a file the
// project is made of: a folder that kept its history and lost the rest is set
// up again, its yes the history's next line.
// Planted failure: a second run that is refused, that rewrites the lock, or
// that takes a kept history for a file already there.
func TestProjectInitTwiceIsDoneWithNothingToDo(t *testing.T) {
	t.Parallel()
	again := func(w *porttest.World, root model.Root, f coreapi.ProjectInit) apply.Outcome {
		f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
		second, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}, "run-2", "v0.0.0-test")
		if err != nil {
			t.Fatal(err)
		}
		return second.Apply(t.Context(), "")
	}
	t.Run("the same release", func(t *testing.T) {
		t.Parallel()
		w, root, f := projectInitWorld(t, followed(t))
		newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		before, _ := w.File(root, ".gragas/lock.json")
		out := again(w, root, f)
		if out.Word != model.Done || !out.Nothing || len(out.Changes) != 0 {
			t.Errorf("a second init = %+v, want done with nothing to change", out)
		}
		if after, _ := w.File(root, ".gragas/lock.json"); after != before {
			t.Error("a second init changed the lock")
		}
	})
	t.Run("another pin", func(t *testing.T) {
		t.Parallel()
		w, root, f := projectInitWorld(t, followed(t))
		newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		before, _ := w.File(root, ".gragas/pin.json")
		f.Parts = []string{"base", "forms"}
		out := again(w, root, f)
		if out.Word == model.Done || out.Cause == nil || !strings.Contains(out.Cause.Error(), "is already there") {
			t.Errorf("a second init with another pin = %+v, want it refused as already there", out)
		}
		if after, _ := w.File(root, ".gragas/pin.json"); after != before {
			t.Error("a refused init changed the pin")
		}
	})
	t.Run("a history kept and no other file", func(t *testing.T) {
		t.Parallel()
		w, root, f := projectInitWorld(t, followed(t))
		newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		for _, p := range []string{".gragas/pin.json", ".gragas/state.json", ".gragas/lock.json"} {
			if err := w.Ports().Writer.Remove(root, p); err != nil {
				t.Fatal(err)
			}
		}
		out := again(w, root, f)
		if out.Word != model.Done || out.Nothing {
			t.Fatalf("an init over a kept history = %+v, want done with the files written", out)
		}
		if _, ok := w.File(root, ".gragas/lock.json"); !ok {
			t.Error("an init over a kept history wrote no lock")
		}
		if h, _ := w.File(root, format.ProjectHistoryFile); strings.Count(h, "\n") != 2 || !strings.Contains(h, `"number":2`) {
			t.Errorf("the history after a second yes =\n%s\nwant two lines, the second number 2", h)
		}
	})
}

// TestProjectInitRefusesAReleaseAtAnotherHashAndWritesNothing: the hash given
// is not the release's, so nothing is written.
func TestProjectInitRefusesAReleaseAtAnotherHashAndWritesNothing(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	f.ContentHash = "t2:" + strings.Repeat("0", 64)
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused {
		t.Fatalf("outcome = %+v, want a refusal", out)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("a refused release left %v", got)
	}
}

func TestProjectInitNamesTheFlagOfAFormThatIsWrong(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	for flag, edit := range map[string]func(*coreapi.ProjectInit){
		"--rulebook":     func(f *coreapi.ProjectInit) { f.Rulebook = "" },
		"--from":         func(f *coreapi.ProjectInit) { f.Source = "" },
		"--version":      func(f *coreapi.ProjectInit) { f.Version = "v1" },
		"--content-hash": func(f *coreapi.ProjectInit) { f.ContentHash = "sha256:" + strings.Repeat("a", 64) },
		"--tags":         func(f *coreapi.ProjectInit) { f.Parts = nil },
	} {
		g := f
		edit(&g)
		_, err := coreapi.InitProject(w.Ports(), root, g, coreapi.Lines{Command: "c", Who: "w"}, "r", "e")
		if err == nil || !strings.Contains(err.Error(), flag) {
			t.Errorf("a form wrong at %s gave %v", flag, err)
		}
	}
}

// filesOf are the files the folder holds, by path.
func filesOf(t *testing.T, w *porttest.World, root model.Root) []string {
	t.Helper()
	var out []string
	for _, dir := range []string{"", ".gragas"} {
		es, err := w.Ports().Tree.List(root, dir, model.Every)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range es {
			if !e.Dir {
				out = append(out, e.Path)
			}
		}
	}
	return out
}

// TestProjectInitRefusesASourceThatHoldsASecretAndNeverShowsIt: a source with
// a password, a query or a user in an https URL is refused as a pin file is,
// and what is said names the part and never the text.
func TestProjectInitRefusesASourceThatHoldsASecretAndNeverShowsIt(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	for _, src := range []string{"https://user:hunter2@example.com/book.git", "https://example.com/book.git?token=hunter2", "https://user@example.com/book.git"} {
		g := f
		g.Source = src
		_, err := coreapi.InitProject(w.Ports(), root, g, coreapi.Lines{Command: "c", Who: "w"}, "r", "e")
		if err == nil || strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), src) {
			t.Errorf("source %q gave %v, want a refusal that does not show it", src, err)
		}
	}
}

// releaseWithPlugins is the stand-in's release tree with two plugins' wasm
// beside the bundle, and the tree's files by their digests as the lock holds
// them.
func releaseWithPlugins(t *testing.T) map[string]string {
	t.Helper()
	tree, _ := parentRelease(followed(t))
	tree["plugins/alpha.wasm"] = "alpha wasm bytes"
	tree["plugins/beta.wasm"] = "beta wasm bytes"
	return tree
}

// TestTheLockHoldsTheDigestsOfTheBundleAndEachPluginsWasmAndTheTagsCommit: the
// lock a project init writes holds the digest of the release's bundle, every
// file of the release by its path and digest, each plugin's wasm among them,
// and the commit the release's tag named. Planted failure: a lock with the
// bundle's digest alone, a wasm left out, or a commit not kept.
func TestTheLockHoldsTheDigestsOfTheBundleAndEachPluginsWasmAndTheTagsCommit(t *testing.T) {
	t.Parallel()
	tree := releaseWithPlugins(t)
	commit := strings.Repeat("c", 40)
	w, root, f := projectInitWorldOf(t, tree, commit)
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("outcome = %+v", out)
	}
	text, _ := w.File(root, ".gragas/lock.json")
	lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(text))
	if err != nil {
		t.Fatalf("the lock written does not read: %v", err)
	}
	if !slices.ContainsFunc(lock.First().Files, func(f model.LockFile) bool {
		return f.Path == format.RulebookFile && f.Digest == digest.Prefix+digest.Hex([]byte(tree[format.RulebookFile]))
	}) {
		t.Errorf("files = %+v; want the bundle's digest among them", lock.First().Files)
	}
	if lock.First().Commit != commit {
		t.Errorf("release commit = %q; want the tag's %s", lock.First().Commit, commit)
	}
	held := map[string]string{}
	for _, d := range lock.First().Files {
		held[d.Path] = d.Digest
	}
	if len(held) != len(tree) {
		t.Errorf("the lock holds files %v; want each of the release's %d", held, len(tree))
	}
	for p, body := range tree {
		if want := digest.Prefix + digest.Hex([]byte(body)); held[p] != want {
			t.Errorf("the lock holds %s as %q; want %s", p, held[p], want)
		}
	}
}

// TestThePlanListsEachPluginWithItsDigest: the plan of a project init, which
// the person says yes to, lists each plugin the release carries by its path
// and the digest of its wasm, so the yes is to those bytes. Planted failure: a
// plan that names no plugin, or one with another digest than the lock holds.
func TestThePlanListsEachPluginWithItsDigest(t *testing.T) {
	t.Parallel()
	tree := releaseWithPlugins(t)
	w, root, f := projectInitWorldOf(t, tree, "")
	shown, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("preview = %+v", shown)
	}
	var lines []string
	for _, s := range shown.Plan.Sections {
		if s.Title == "plugins the release carries" {
			lines = s.Lines
		}
	}
	for _, p := range []string{"plugins/alpha.wasm", "plugins/beta.wasm"} {
		want := p + " " + digest.Prefix + digest.Hex([]byte(tree[p]))
		if !slices.Contains(lines, want) {
			t.Errorf("the plan lists %q; want the line %q", lines, want)
		}
	}
	if len(lines) != 2 {
		t.Errorf("the plan lists %q; want the two plugins and no other file", lines)
	}
}

// folderInitWorld is projectInitWorld over a versions folder: the release is a
// folder the source holds, whose Medium.Release names no commit and no message,
// so nothing states its fingerprint.
func folderInitWorld(t *testing.T) (*porttest.World, model.Root, coreapi.ProjectInit, string) {
	t.Helper()
	w, root, f := projectInitWorld(t, followed(t))
	tree, _ := parentRelease(followed(t))
	w.SeedFolderRelease(bookFrom, "v0.9.0", tree)
	hash := porttest.TreeSum(tree)
	f.ContentHash = ""
	return w, root, f, hash
}

// TestProjectInitPinsTheFingerprintOfAVersionsFolderItComputes: a folder states
// no fingerprint, so a yes with no content hash pins the one computed from the
// copy, and the lock keeps no commit.
// Planted failure: a folder pinned at no hash, or a commit invented for it.
func TestProjectInitPinsTheFingerprintOfAVersionsFolderItComputes(t *testing.T) {
	t.Parallel()
	w, root, f, hash := folderInitWorld(t)
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("outcome = %+v", out)
	}
	pin, _ := w.File(root, ".gragas/pin.json")
	got, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(pin))
	if err != nil || got.Rulebook == "" {
		t.Errorf("the pin written = %+v, %v", got, err)
	}
	lockText, _ := w.File(root, ".gragas/lock.json")
	lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(lockText))
	if err != nil {
		t.Fatalf("the lock does not read: %v", err)
	}
	if lock.First().Commit != "" {
		t.Errorf("the lock of a folder names the commit %q; want none", lock.First().Commit)
	}
	if lock.First().Fingerprint != hash {
		t.Errorf("the lock holds %q, want the computed %q", lock.First().Fingerprint, hash)
	}
}

// TestProjectInitRefusesAVersionsFolderAtAnotherHash: a content hash that is
// not the folder's computed fingerprint writes nothing.
func TestProjectInitRefusesAVersionsFolderAtAnotherHash(t *testing.T) {
	t.Parallel()
	w, root, f, _ := folderInitWorld(t)
	f.ContentHash = "t2:" + strings.Repeat("0", 64)
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused {
		t.Fatalf("outcome = %+v, want a refusal", out)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("a refused folder left %v", got)
	}
}

// TestAFirstInitRefusesAPackagesWiderTags. Risk: a first init plans and builds
// a package by a tag that the pin it writes does not have, and check is not
// ready at once.
func TestAFirstInitRefusesAPackagesWiderTags(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	w.Seed(string(root), map[string]string{"apps/b/.gragas/pin.json": `{"format":1,"tags":["part:base","part:std"]}` + "\n"})
	f.Files.Manifest = ".gragas/manifest.json"
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word == model.Done || out.Cause == nil || !strings.Contains(out.Cause.Error(), "apps/b/.gragas/pin.json: has the tag part:std, which .gragas/pin.json does not") {
		t.Errorf("init ended %s: %v", out.Word, out.Cause)
	}
	if got := filesOf(t, w, root); !slices.Equal(got, []string{"apps/b/.gragas/pin.json"}) {
		t.Errorf("the project holds %q, want the package's pin alone", got)
	}
}
