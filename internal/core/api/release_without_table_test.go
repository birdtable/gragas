package coreapi_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// newerParent is the way on for a project on a release of the stand-in that
// holds no rulebook.json.
const newerParent = "take a newer release of fixture-parent, or ask its maintainer for one (the release notes of gragas say how a project on an older one is moved)"

// tagSays seeds the upgrade's source with version again, holding files and with
// message as its tag's.
func tagSays(version, message string, files map[string]string) func(*testing.T, *porttest.World, *porttest.StandinPlugin) {
	return func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		w.SeedRelease(upFrom, "v"+version, files)
		w.SeedTag(upFrom, "v"+version, strings.Repeat("ab", 20), message)
	}
}

// TestAnUpgradeSaysWhatIsKnownOfAReleaseItDoesNotRead: an upgrade from, or to,
// a release with the fingerprint held and no rulebook.json says that it holds
// none and asks for a newer one, naming no command; one whose tag states no
// fingerprint is asked of its maintainer, made with gragas release.
// Risk: a project told to ask for a release made with gragas release where the
// one it is on was made so. Planted: wayOut with one answer for both causes.
func TestAnUpgradeSaysWhatIsKnownOfAReleaseItDoesNotRead(t *testing.T) {
	t.Parallel()
	const built = "ask the maintainer of fixture-parent for a release made with gragas release"
	older := sourceTree()
	sum := porttest.TreeSum(older)
	lists := []string{"1.0.0", "1.2.0"}
	for name, c := range map[string]struct {
		u          upProject
		says, hint string
		not        string // what neither the reason nor the hint says
	}{
		"the project's own": {
			u: upProject{lists: lists, git: true, pin: "1.0.0", lock: "1.0.0",
				files: map[string]string{pinFile: upPin("1.0.0", sum), upLock: upLockOf("1.0.0", sum, older)},
				plant: tagSays("1.0.0", porttest.TagMessage("fixture-parent", "1.0.0", sum), older)},
			says: release.NoTable, hint: newerParent, not: release.MadeFirst,
		},
		"the target": {
			u: upProject{lists: lists, git: true, pin: "1.0.0", lock: "1.0.0",
				plant: tagSays("1.2.0", porttest.TagMessage("fixture-parent", "1.2.0", sum), older)},
			says: release.NoTable, hint: newerParent, not: release.MadeFirst,
		},
		"a tag that states no fingerprint": {
			u: upProject{lists: lists, git: true, pin: "1.0.0", lock: "1.0.0",
				plant: tagSays("1.2.0", "release fixture-parent 1.2.0\n", older)},
			says: release.MadeFirst, hint: built, not: release.NoTable,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, _, r, err := upgraded(t, c.u)
			if err != nil || r == nil || r.Word() != model.Refused {
				t.Fatalf("got %+v, %v; want it refused", r, err)
			}
			if !strings.Contains(r.Observed(), c.says) || !strings.HasPrefix(r.Hint(), c.hint) {
				t.Errorf("refused with %q and %q, want %q and %q", r.Observed(), r.Hint(), c.says, c.hint)
			}
			if all := r.Observed() + " " + r.Hint(); strings.Contains(all, c.not) {
				t.Errorf("%q says %q too", all, c.not)
			}
		})
	}
}

// TestCheckAndStatusOverAReleaseWithNoRulebookAreNotReady: a project whose
// pinned release is held and holds no rulebook this gragas reads, none at all or
// the tables of an older one, ends check and status not ready, with the reason
// and the way on an upgrade gives.
// Risk: a run that ends on a fault in a table, and names no release and no way
// on. Planted: pinnedBook without its look for the older table.
func TestCheckAndStatusOverAReleaseWithNoRulebookAreNotReady(t *testing.T) {
	t.Parallel()
	for name, older := range map[string]map[string]string{
		"no rulebook at all":         {"README.md": "an older rulebook\n"},
		"the tables of an older one": {"rulebook.jsonl": `{"name":"fixture-parent","version":"1.0.0"}` + "\n", "rules.jsonl": "", "bundle.json": "{}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			notReadyOver(t, older)
		})
	}
}

// notReadyOver holds check and status to the end over a pinned release that
// holds the files older.
func notReadyOver(t *testing.T, older map[string]string) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Seed(releasesCache, nil)
	hash := w.SeedAnnotatedRelease(upFrom, "v1.0.0", "fixture-parent", older)
	if _, err := releasedRoot(t.Context(), w.Ports().Medium, upFrom, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	root := w.Seed(upRepo, map[string]string{".git": "gitdir: elsewhere\n", pinFile: upPin("1.0.0", hash), upLock: upLockOf("1.0.0", hash, older)})
	p := w.Ports()
	releases := coreapi.Releases{Cache: releasesCache, Contracts: p.Schema}
	files := coreapi.ProjectNames{Lock: upLock}
	_, checked := coreapi.CheckProjectAt(t.Context(), p, string(root), pinFile, coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Files: files, Releases: releases})
	_, stated := coreapi.StatusAt(t.Context(), p, string(root), pinFile, coreapi.StatusAsk{Engine: "v1.0.0", Files: files, Releases: releases, Contracts: p.Schema})
	for name, err := range map[string]error{"check": checked, "status": stated} {
		if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "release 1.0.0 of fixture-parent, which "+pinFile+" names, "+release.NoTable) {
			t.Errorf("%s ends on %v, want it not ready saying %q", name, err, release.NoTable)
			continue
		}
		if next := coreapi.ProjectNext(err, "gragas check", spaced); next != newerParent {
			t.Errorf("%s says to do %q, want %q", name, next, newerParent)
		}
	}
}

// TestAParentWithNoTableIsToBePinnedNewer: the fetch of a parent that holds no
// rulebook.json is refused, and asks for a newer one to pin, with no word of a
// project.
// Risk: a rulebook told how a project is moved.
func TestAParentWithNoTableIsToBePinnedNewer(t *testing.T) {
	t.Parallel()
	older := sourceTree()
	w, root := completedHolding(t, older, map[string]string{"rulebook.yaml": overlayIdentity(porttest.TreeSum(older))})
	_, err := coreapi.FetchParent(t.Context(), w.Ports(), root, parentReleases(w), coreapi.FetchAsk{})
	var r interface {
		error
		Word() model.Word
		Hint() string
	}
	if !errors.As(err, &r) || r.Word() != model.Refused || !strings.Contains(r.Error(), release.NoTable) {
		t.Fatalf("the parent's fetch ends on %v, want it refused saying %q", err, release.NoTable)
	}
	if want := "pin a newer release of fixture-parent, or ask its maintainer for one, then run " + coreapi.FetchParentLine; r.Hint() != want {
		t.Errorf("it says to do %q, want %q", r.Hint(), want)
	}
}

// TestThePlanOverAReplacedPinSaysWhyItGoes: init over a pin with no lock says
// of the release it leaves what is known of it: that it holds no rulebook.json,
// or that it was not made with gragas release, and never the one for the other.
// Risk: a project on a release of an older gragas told that it pinned a
// rulebook's source. Planted: replacedReason with one answer for both causes.
func TestThePlanOverAReplacedPinSaysWhyItGoes(t *testing.T) {
	t.Parallel()
	const unmade = "release 0.8.0 was not made with gragas release, so no project is set up on it"
	var book model.Book
	if err := json.Unmarshal([]byte(followed(t)), &book); err != nil {
		t.Fatal(err)
	}
	wholeValues(book.Rules)
	book.Identity.Version = "0.8.0"
	whole, _ := parentRelease(bookText(t, book))
	for name, c := range map[string]struct {
		tree      map[string]string
		message   string // of the tag, "" for a release's own
		says, not string
	}{
		"no rulebook.json":           {tree: sourceTree(), says: "release 0.8.0 " + release.NoTable, not: "was not made with"},
		"the tables of an older one": {tree: map[string]string{"rulebook.jsonl": "{}\n", "bundle.json": "{}\n"}, says: "release 0.8.0 " + release.NoTable, not: "was not made with"},
		"a tag with no fingerprint":  {tree: whole, message: "the source at 0.8.0\n", says: unmade, not: release.NoTable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := pinnedByHand(t, c.tree, map[string]string{pinFile: handPin(porttest.TreeSum(c.tree))})
			if c.message != "" {
				w.SeedTag(bookFrom, "v0.8.0", strings.Repeat("ab", 20), c.message)
			}
			out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
			if !ok {
				t.Fatalf("no plan: %s, %v, %v", out.Word, out.Refusal, out.Cause)
			}
			if said := strings.Split(allLines(out.Plan), "\n"); !slices.Contains(said, c.says) {
				t.Errorf("the plan lacks the line %q:\n%s", c.says, strings.Join(said, "\n"))
			}
			if all := allLines(out.Plan); strings.Contains(all, c.not) || strings.Contains(all, "no bundle") {
				t.Errorf("the plan says another reason too:\n%s", all)
			}
		})
	}
}
