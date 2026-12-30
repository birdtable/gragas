package coreapi_test

import (
	"context"
	"errors"
	"github.com/birdtable/gragas/internal/core/format"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// altered is a Remote beside which something else writes: the files of each
// folder of picks it walks are changed by alter, once the walk is answered, or
// before it is made when first is set.
type altered struct {
	port.Remote
	w     *porttest.World
	picks func(root model.Root) bool
	alter func(files map[string]string)
	first bool
	walk  int // the walk of the folder it is altered at, counted from 0
	n     int // the walks made of it
}

func (a *altered) SumFiles(ctx context.Context, root model.Root) (model.TreeSum, error) {
	got, err := a.Remote.SumFiles(ctx, root)
	if err != nil || !a.picks(root) {
		return got, err
	}
	if a.n++; a.n != a.walk+1 {
		return got, nil
	}
	files := map[string]string{}
	for at := range got.Files {
		files[at], _ = a.w.File(root, at)
	}
	a.alter(files)
	a.w.Seed(string(root), files)
	if a.first {
		return a.Remote.SumFiles(ctx, root)
	}
	return got, nil
}

// saidOf is what a command that ended refused says, whether as r or as err, and
// "" for one that did not.
func saidOf(r *model.Refusal, err error) string {
	if err != nil {
		return err.Error()
	}
	if r != nil && r.Word() == model.Refused {
		return r.Observed()
	}
	return ""
}

// TestAReleaseAlteredAfterItsWalkIsRefused: switch, fetch, init and upgrade
// each hold the release they read to the walk that gave it its fingerprint. A
// bundle that changes or goes once the release was walked, and a file that
// comes, are each refused, by name and as what became of it, whichever release
// of the command it is.
//
// Risk: what else writes to the cache puts a rule in a release after it was
// judged. Planted: Unlike's test in listTree taken out misses the bundle gone,
// with listFile's digest test out too the changed bundle and the added file are
// let through, and that one out alone parses the bundle that is no JSON.
func TestAReleaseAlteredAfterItsWalkIsRefused(t *testing.T) {
	t.Parallel()
	const added = "go/errors/added.yaml"
	alters := map[string]struct {
		at    string
		says  string
		alter func(files map[string]string)
	}{
		"the bundle changed": {at: format.RulebookFile, says: "changed after", alter: func(files map[string]string) { files[format.RulebookFile] += "\n" }},
		"the bundle no JSON": {at: format.RulebookFile, says: "changed after", alter: func(files map[string]string) { files[format.RulebookFile] = "{" }},
		"a file added":       {at: added, says: "was put in", alter: func(files map[string]string) { files[added] = "rules: []\n" }},
		"the bundle gone":    {at: format.RulebookFile, says: "is gone since", alter: func(files map[string]string) { delete(files, format.RulebookFile) }},
	}
	for name, c := range map[string]struct {
		of   string // what the bundle of the release altered holds
		walk int    // the walk its files are read after, counted from 0
		run  func(t *testing.T, over beside) string
	}{
		"switch, the release pinned":  {of: `"name": "fixture-parent"`, walk: 1, run: switchBeside},
		"switch, its target":          {of: `"name": "globex"`, run: switchFetching},
		"fetch":                       {of: `"name": "fixture-parent"`, run: fetchBeside},
		"init":                        {of: `"name": "fixture-parent"`, run: initBeside},
		"upgrade, the release locked": {of: `"version": "1.0.0"`, run: upgradeBeside},
		"upgrade, its target":         {of: `"version": "1.2.0"`, run: upgradeBeside},
	} {
		for how, a := range alters {
			t.Run(name+"/"+how, func(t *testing.T) {
				t.Parallel()
				var remote *altered
				said := c.run(t, func(w *porttest.World) port.Ports {
					p := w.Ports()
					remote = &altered{Remote: p.Remote, w: w, alter: a.alter, walk: c.walk, picks: func(root model.Root) bool {
						bundle, _ := w.File(root, format.RulebookFile)
						// a release's rulebook.json is written compact or indented
						return strings.Contains(strings.ReplaceAll(bundle, `": `, `":`), strings.ReplaceAll(c.of, `": `, `":`))
					}}
					p.Remote = remote
					return p
				})
				if remote.n != c.walk+1 {
					t.Fatalf("the release was walked %d times, want %d and then its files read", remote.n, c.walk+1)
				}
				want := a.at + " " + a.says
				if !strings.Contains(said, want) || !strings.Contains(said, "held to its fingerprint") {
					t.Errorf("it said %q, want %q of the held release", said, want)
				}
			})
		}
	}
}

// beside is the ports of a world, with what else writes there.
type beside func(w *porttest.World) port.Ports

// switchFetching is switchBeside with the target not in the cache yet.
func switchFetching(t *testing.T, over beside) string {
	t.Helper()
	w, _, toHash := switchWorld(t, "fixture-parent", "globex", false)
	return saidOf(switchTo(t, w, over(w), "globex", toHash))
}

// TestASwitchFetchesAgainATargetAlteredInTheCache: a target the cache holds
// already, changed there once it was walked, is not read: the copy goes, the
// release is fetched again and walked, and the switch is planned from that one.
//
// Risk: a rule put in the cached copy is taken for the target's own.
func TestASwitchFetchesAgainATargetAlteredInTheCache(t *testing.T) {
	t.Parallel()
	const added = "go/errors/added.yaml"
	var at model.Root
	var remote *altered
	var world *porttest.World
	said := switchBeside(t, func(w *porttest.World) port.Ports {
		p := w.Ports()
		world = w
		remote = &altered{Remote: p.Remote, w: w, alter: func(files map[string]string) { files[added] = "rules: []\n" }, picks: func(root model.Root) bool {
			bundle, _ := w.File(root, format.RulebookFile)
			if !strings.Contains(strings.ReplaceAll(bundle, `": `, `":`), `"name":"globex"`) {
				return false
			}
			at = root
			return true
		}}
		p.Remote = remote
		return p
	})
	if said != "" || remote.n != 2 {
		t.Fatalf("it said %q after %d walks of the target, want the switch planned after 2", said, remote.n)
	}
	if _, there := world.File(at, added); there {
		t.Errorf("the cached target still holds %s", added)
	}
}

// switchBeside is what a switch says, from fixture-parent to globex, each in
// the cache already.
func switchBeside(t *testing.T, over beside) string {
	t.Helper()
	w, _, toHash := switchWorld(t, "fixture-parent", "globex", true)
	return saidOf(switchTo(t, w, over(w), "globex", toHash))
}

// fetchBeside is what a rulebook's fetch of its parent says; it keeps no
// release it refuses.
func fetchBeside(t *testing.T, over beside) string {
	t.Helper()
	w, root := completed(t)
	_, err := coreapi.FetchParent(t.Context(), over(w), root, parentReleases(w), coreapi.FetchAsk{})
	if cachedParent(t, w) {
		t.Error("the altered release was kept")
	}
	return saidOf(nil, err)
}

// initBeside is what a project's init says; it writes nothing in the project.
func initBeside(t *testing.T, over beside) string {
	t.Helper()
	w, root, f := placingWorld(t, placingRelease(t))
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	c, err := coreapi.InitProject(over(w), root, f, coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}, "run-1", "v0.0.0-test")
	if err != nil {
		return err.Error()
	}
	out := c.Apply(t.Context(), "")
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("the run left %v", got)
	}
	return saidOf(out.Refusal, out.Cause)
}

// upgradeBeside is what an upgrade says, from 1.0.0 to 1.2.0.
func upgradeBeside(t *testing.T, over beside) string {
	t.Helper()
	u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0", run: "run-1"}
	w := upWorld(t, u)
	_, r, err := upgradeWith(t, over(w), w, u)
	return saidOf(r, err)
}

// TestACheckerFolderAlteredWhileAReleaseReadsItIsRefused: the files a release
// ships from a checker folder are the ones the folder's stated digest is of. A
// file that changes, comes or goes between the read and the digest is refused
// by name, and no release is planned. A .git that comes to the folder after the
// read is in neither the release nor the digest, and the release is planned;
// one that was there is refused (TestACheckerFolderWithAGitInItIsRefused).
//
// Risk: a release that says it ships the folder of one digest and ships another
// one's files. Planted: Unlike's test in ownerFiles taken out plans each.
func TestACheckerFolderAlteredWhileAReleaseReadsItIsRefused(t *testing.T) {
	t.Parallel()
	for dir, file := range map[string]string{ownerESLint: "index.js", "/owner/analyzers": "wrap/wrap.go"} {
		for how, c := range map[string]struct {
			at    string // the file refused, "" for none
			alter func(files map[string]string)
		}{
			"a file changed":    {at: file, alter: func(files map[string]string) { files[file] += "\n" }},
			"a file added":      {at: "added.txt", alter: func(files map[string]string) { files["added.txt"] = "new\n" }},
			"a file gone":       {at: file, alter: func(files map[string]string) { delete(files, file) }},
			"a .git that comes": {alter: func(files map[string]string) { files[".git/config"] = "[core]\n" }},
		} {
			t.Run(dir+"/"+how, func(t *testing.T) {
				t.Parallel()
				w, ask := ownerWorld(t, "package wrap\n")
				p := w.Ports()
				remote := &altered{Remote: p.Remote, w: w, alter: c.alter, first: true, picks: func(root model.Root) bool { return string(root) == dir }}
				p.Remote = remote
				plan, err := coreapi.PlanRelease(t.Context(), p, ask)
				if remote.n != 1 {
					t.Fatalf("the folder was walked %d times, want once", remote.n)
				}
				if c.at == "" {
					if err != nil || plan.Fingerprint == "" {
						t.Errorf("PlanRelease = %+v, %v; want a release to write", plan, err)
					}
					return
				}
				if r, ok := errors.AsType[*release.Refusal](err); !ok || !strings.HasPrefix(r.Msg, c.at+" of the checker folder "+dir+" changed while") || r.Hint == "" {
					t.Errorf("PlanRelease: %v; want %s of %s refused as changed", err, c.at, dir)
				}
			})
		}
	}
}

// TestAReleaseFolderAlteredAfterItsWalkIsNotTagged: a tag's plan states the
// fingerprint of the files it read. A bundle that changes or goes once the
// folder was walked, a file that comes, and one that comes to a folder that
// held none, are each refused by name, with nothing tagged.
//
// Risk: a tag whose message names the release of one bundle at the fingerprint
// of another. Planted: PlanTag's walk not given to listTree plans the changed
// bundle and the added file.
func TestAReleaseFolderAlteredAfterItsWalkIsNotTagged(t *testing.T) {
	t.Parallel()
	const added = "go/errors/added.yaml"
	other := strings.ReplaceAll(tagFolderFiles()[format.RulebookFile], tagVersion, "1.3.0")
	for how, c := range map[string]struct {
		holds map[string]string
		at    string
		says  string
		alter func(files map[string]string)
	}{
		"the bundle another release's": {tagFolderFiles(), format.RulebookFile, "changed after", func(files map[string]string) { files[format.RulebookFile] = other }},
		"the bundle gone":              {tagFolderFiles(), format.RulebookFile, "is gone since", func(files map[string]string) { delete(files, format.RulebookFile) }},
		"a file added":                 {tagFolderFiles(), added, "was put in", func(files map[string]string) { files[added] = "rules: []\n" }},
		"a bundle in an empty folder":  {map[string]string{}, format.RulebookFile, "was put in", func(files map[string]string) { files[format.RulebookFile] = other }},
	} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			w := tagWorld(t, aRepo())
			w.Seed(tagFolder, c.holds)
			p := w.Ports()
			remote := &altered{Remote: p.Remote, w: w, alter: c.alter, picks: func(root model.Root) bool { return string(root) == tagFolder }}
			p.Remote = remote
			plan, err := coreapi.PlanReleaseTag(t.Context(), p, coreapi.TagAsk{Root: tagBook, Folder: tagFolder})
			if remote.n != 1 {
				t.Fatalf("the folder was walked %d times, want once", remote.n)
			}
			if plan.Message != "" {
				t.Errorf("PlanReleaseTag = %+v; want no message", plan)
			}
			tagRefused(t, err, model.Refused, c.at+" "+c.says)
			if r, _, _ := coreapi.RefusalOf(err); r == nil || !strings.Contains(r.Hint(), "when nothing writes to the folder") {
				t.Errorf("the hint does not say to run it again: %v", err)
			}
			if len(w.Tags) != 0 {
				t.Errorf("tagged %+v; want nothing", w.Tags)
			}
		})
	}
}

// TestACheckerFolderWithAGitInItIsRefused: a folder of checker code that holds
// a .git, a repository's folder or a linked checkout's file, at its root or
// below, in any case, is refused by the path before any of it is read. A name
// that only begins so is a file like another; a .gitignore is no .git, and is
// refused as a file no installer takes.
//
// Risk: a release that ships a repository's own files, its settings and its
// history, which the digest stated for the folder leaves out.
func TestACheckerFolderWithAGitInItIsRefused(t *testing.T) {
	t.Parallel()
	const dir = ownerESLint
	git := func(at string) string { return "the checker folder " + dir + " holds " + at + "," }
	for file, refused := range map[string]string{
		".git/config":          git(".git"),
		".git":                 git(".git"),
		"rules/.git/HEAD":      git("rules/.git"),
		"rules/.GIT":           git("rules/.GIT"),
		".gitignore":           "the release holds checkers/house-eslint/.gitignore,",
		"rules/x.git/index.js": "",
		".gitkeep":             "",
	} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			// a file that is no .git is one the checkout holds too, as release asks
			// of every file it is given
			var held map[string]string
			if !strings.HasPrefix(refused, "the checker folder ") {
				held = map[string]string{"checkers/house-eslint/" + file: "plain\n"}
			}
			w, ask := ownerWorldOf(t, "package wrap\n", held)
			w.Seed(dir, map[string]string{"index.js": "export default {}\n", file: "plain\n"})
			plan, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			if refused == "" {
				if err != nil || plan.Fingerprint == "" {
					t.Errorf("PlanRelease = %+v, %v; want a release to write", plan, err)
				}
				return
			}
			r, ok := errors.AsType[*release.Refusal](err)
			if !ok || !strings.HasPrefix(r.Msg, refused) || r.Hint == "" {
				t.Errorf("PlanRelease: %v; want a refusal that begins %q", err, refused)
			}
		})
	}
}

// TestARulebookWithAGitInItsCheckerCodeIsNotReleased: the rulebook's own
// checker code is held to the same: validate's finding names the .git, and a
// rulebook with a finding is not ready to release.
// Risk: the one way in refused and the other left open.
func TestARulebookWithAGitInItsCheckerCodeIsNotReleased(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"checkers/wrapcheck-plugin/.git", "checkers/wrapcheck-plugin/testdata/.git/HEAD"} {
		w, root := releasableWorld(t, "repo", unblocked(t, map[string]string{file: "gitdir: elsewhere\n"}), porttest.Repo{})
		_, err := coreapi.PlanRelease(t.Context(), w.Ports(), checkersAsk(t, root, coreapi.Releases{Contracts: w.Ports().Schema}))
		if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "a repository's own .git") {
			t.Errorf("%s: PlanRelease: %v; want the rulebook not ready over its .git", file, err)
		}
	}
}
