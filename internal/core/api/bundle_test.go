package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// parentNotices is the notices of v that say the parent was not fetched.
func parentNotices(v model.Validation) []string {
	var out []string
	for _, n := range v.Notices {
		if strings.HasPrefix(n.Msg, "parent not fetched:") {
			out = append(out, n.Msg)
		}
	}
	return out
}

// plainNotice is the notice of a parent that was not fetched, with no why:
// the one check has always given.
const plainNotice = "parent not fetched: fixture-parent 0.9.0, so"

// TestAReadOfTheCacheAloneFetchesNothingAndReadsWhatAFetchKept: a run that
// fetches nothing, as validate and check are, says only that the parent was
// not fetched, with or without git, and fetches nothing; a read that
// fetches keeps the parent and checks the overlay against it, and the run
// that fetches nothing then reads it from the cache. Planted failure: check
// or validate fetching, or the cached parent left unread.
func TestAReadOfTheCacheAloneFetchesNothingAndReadsWhatAFetchKept(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	readOnly := func(w *porttest.World) coreapi.Releases {
		return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	}
	fetching := func(w *porttest.World) coreapi.Releases {
		return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true, Again: "gragas validate"}
	}
	w, root := completed(t)
	noGit, groot := completed(t)
	noGit.RemoteMissing()
	for name, tc := range map[string]struct {
		w    *porttest.World
		root model.Root
	}{"an empty cache": {w, root}, "no git": {noGit, groot}} {
		v, err := coreapi.ValidateReleased(ctx, tc.w.Ports(), tc.root, "", readOnly(tc.w))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := parentNotices(v); len(got) != 1 || !strings.HasPrefix(got[0], plainNotice) {
			t.Errorf("%s: notices = %q, want the plain one", name, got)
		}
	}
	if cachedParent(t, w) {
		t.Fatal("a run that fetches nothing fetched the parent")
	}
	v, err := coreapi.ValidateReleased(ctx, w.Ports(), root, "", fetching(w))
	if err != nil {
		t.Fatal(err)
	}
	if got := parentNotices(v); len(got) != 0 {
		t.Errorf("a read that fetches: notices = %q, want the parent read", got)
	}
	if !cachedParent(t, w) {
		t.Fatal("a read that fetches did not keep the parent it fetched")
	}
	v, err = coreapi.ValidateReleased(ctx, w.Ports(), root, "", readOnly(w))
	if err != nil {
		t.Fatal(err)
	}
	if got := parentNotices(v); len(got) != 0 {
		t.Errorf("a read of the cache: notices = %q, want the parent read", got)
	}
}

// parentRefusals is the findings of v that say the parent was refused.
func parentRefusals(v model.Validation) []model.Finding {
	var out []model.Finding
	for _, f := range v.Findings {
		if strings.HasPrefix(f.Msg, "the parent fixture-parent 0.9.0 was refused (") {
			out = append(out, f)
		}
	}
	return out
}

// TestARefusedParentIsAFindingAndOneNotReachedANotice: a release whose
// content hash is not the pin's is a finding naming the mismatch and the
// field to mend, not a notice, and nothing is cached; a copy in the cache
// whose bundle changed after it was fetched is a finding too, in a run
// that fetches nothing; with no git, the notice names the pin and that the
// run has none. Planted failure: a refused release read, a refusal that is
// only a notice, or the plain notice where a fetch failed.
func TestARefusedParentIsAFindingAndOneNotReachedANotice(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	fetching := func(w *porttest.World) coreapi.Releases {
		return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true, Again: "gragas validate"}
	}
	other, _ := parentRelease("{}\n")
	wrong, wroot := completedWith(t, other)
	v, err := coreapi.ValidateReleased(ctx, wrong.Ports(), wroot, "", fetching(wrong))
	if err != nil {
		t.Fatal(err)
	}
	if got := parentRefusals(v); len(got) != 1 || !strings.Contains(got[0].Msg, "refused ("+string(release.HashMismatch)+")") ||
		!strings.Contains(got[0].Fix, "content_hash in "+format.RulebookFile) || len(parentNotices(v)) != 0 {
		t.Errorf("a wrong hash: findings %+v, notices %q, want one finding naming the mismatch and the field", v.Findings, parentNotices(v))
	}
	if cachedParent(t, wrong) {
		t.Error("a refused parent was cached")
	}

	changed, croot := completed(t)
	if _, err := coreapi.ValidateReleased(ctx, changed.Ports(), croot, "", fetching(changed)); err != nil {
		t.Fatal(err)
	}
	at, err := cachedRoot(ctx, changed.Ports().Medium, parentSource, parentTag)
	if err != nil {
		t.Fatal(err)
	}
	tag, _ := parentRelease(standIn(t))
	tag[format.RulebookFile] += "\n"
	changed.Seed(string(at), tag)
	v, err = coreapi.ValidateReleased(ctx, changed.Ports(), croot, "", coreapi.Releases{Cache: releasesCache, Contracts: changed.Ports().Schema})
	if err != nil {
		t.Fatal(err)
	}
	if got := parentRefusals(v); len(got) != 1 || !strings.Contains(got[0].Msg, "refused (") || len(parentNotices(v)) != 0 {
		t.Errorf("a changed copy in the cache: findings %+v, notices %q, want one finding", v.Findings, parentNotices(v))
	}

	noGit, groot := completed(t)
	noGit.RemoteMissing()
	v, err = coreapi.ValidateReleased(ctx, noGit.Ports(), groot, "", fetching(noGit))
	if err != nil {
		t.Fatal(err)
	}
	if got := parentNotices(v); len(got) != 1 || strings.HasPrefix(got[0], plainNotice) || !strings.Contains(got[0], "this run has none") || len(parentRefusals(v)) != 0 {
		t.Errorf("no git: notices = %q, want one naming that the run has none and no finding", got)
	}
}

// TestAPinnedReleaseWithNoBundleAsksForABuiltOne: a parent or an import whose
// release has the pin's content hash and holds no rulebook.json is refused, and
// what validate's finding and gragas release's plan say to do is to pin a
// newer release, never to hold the pin to a hash it has already. Planted: either one with the hint of a hash that is not the
// release's.
func TestAPinnedReleaseWithNoBundleAsksForABuiltOne(t *testing.T) {
	t.Parallel()
	const way = "pin a newer release of fixture-parent, or ask its maintainer for one, then "
	source := map[string]string{"rulebook.yaml": "name: fixture-parent\n"}
	hash := porttest.TreeSum(source)
	extends := overlayFiles(hash)["rulebook.json"]
	imports := overlayFiles(hash, func(b *model.Book) {
		b.Identity.Kind, b.Identity.Extends = model.KindBase, nil
		b.Identity.Imports = []model.Import{{Rulebook: "fixture-parent", Version: "0.9.0", Parts: []string{"go"}, ContentHash: model.Digest(hash)}}
	})["rulebook.json"]
	for role, identity := range map[string]string{"parent": extends, "import": imports} {
		t.Run(role, func(t *testing.T) {
			t.Parallel()
			w, root := completedHolding(t, source, map[string]string{"rulebook.json": identity})
			v, err := coreapi.ValidateReleased(t.Context(), w.Ports(), root, "", releaseAsk(w))
			if err != nil {
				t.Fatal(err)
			}
			said := "the " + role + " fixture-parent 0.9.0 was refused (" + string(release.FileMissing) + ")"
			at := slices.IndexFunc(v.Findings, func(f model.Finding) bool { return strings.HasPrefix(f.Msg, said) })
			if at < 0 || !strings.HasPrefix(v.Findings[at].Fix, way) || strings.Contains(v.Findings[at].Fix, "content_hash") {
				t.Errorf("validate finds %+v, want one that says %q, its fix %q", v.Findings, said, way)
			}
		})
	}

	w, _ := completedWith(t, source)
	_, err := coreapi.TowardBooks(t.Context(), w.Ports(), releaseAsk(w), houseBook(hash, parentSource))
	ref, ok := errors.AsType[*release.Refusal](err)
	if !ok || ref.Hint != way+"run gragas release" || !strings.Contains(ref.Msg, release.NoTable) {
		t.Errorf("a rule map toward it: %+v (%v), want it refused with %q", ref, err, way)
	}
}

// swapped is a Tree that answers other bytes for the file at: one that changed
// after the walk that gave the release its fingerprint, which is the Remote's.
type swapped struct {
	port.Tree
	at    string // the file that changes
	reads atomic.Int32
}

func (s *swapped) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	data, err := s.Tree.ReadWithin(root, p, limit, names)
	if p == s.at && strings.HasPrefix(string(root), releasesCache) && err == nil {
		s.reads.Add(1)
		data = append(data, '\n')
	}
	return data, err
}

// TestABundleThatChangesAfterItsDigestIsCheckedIsRefused: the bundle is read
// once the release is held to its fingerprint, and held to the digest the
// fingerprint was made from, so a bundle that changes between the two is
// refused, file-changed, and is a finding. Planted failure: listFile's digest
// compare and Unlike's in listTree dropped, so the bytes read are not the bytes
// checked.
func TestABundleThatChangesAfterItsDigestIsCheckedIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	p := w.Ports()
	tree := &swapped{Tree: p.Tree, at: format.RulebookFile}
	p.Tree = tree
	v, err := coreapi.ValidateReleased(ctx, p, root, "", coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true, Again: "gragas validate"})
	if err != nil {
		t.Fatal(err)
	}
	if n := tree.reads.Load(); n != 1 {
		t.Fatalf("the bundle was read %d times, want once", n)
	}
	if got := parentRefusals(v); len(got) != 1 || !strings.Contains(got[0].Msg, "refused ("+string(release.FileChanged)+")") ||
		!strings.Contains(got[0].Msg, "changed after the release was held to its fingerprint") {
		t.Errorf("findings = %+v, want one: the bundle refused as changed", v.Findings)
	}
}
