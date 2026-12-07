package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// taggedAt seeds root as a repository holding each tag's release files.
func taggedAt(w *porttest.World, root model.Root, tags map[string]map[string]string) {
	revs := map[string]porttest.Rev{}
	for name, files := range tags {
		revs[name] = porttest.Rev{Commit: "c-" + name, Files: files}
	}
	w.SeedRepo(root, porttest.Repo{Tags: revs})
}

func releaseAsk(w *porttest.World) coreapi.Releases {
	return coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true, Again: "gragas release"}
}

// houseBook is a book that is an overlay of the stand-in parent, held to hash,
// with a rule map toward each of toward.
func houseBook(hash string, toward ...string) model.Book {
	b := model.Book{Identity: model.RulebookIdentity{Name: "house", Kind: model.KindOverlay,
		Extends: &model.Extends{Rulebook: parentSource, Version: "0.9.0", ContentHash: model.Digest(hash)}}}
	for _, name := range toward {
		b.RuleMaps = append(b.RuleMaps, model.RuleMapDecl{Format: 3, Toward: name})
	}
	return b
}

// TestTheLastReleaseTagIsTheHighestVersionAndNotTheLatestName: the previous
// bundle is read at the highest release version, compared as numbers, and a
// tag that is not a release is no release.
func TestTheLastReleaseTagIsTheHighestVersionAndNotTheLatestName(t *testing.T) {
	t.Parallel()
	tag, ok := coreapi.LastReleaseTag([]model.Tag{{Name: "v0.9.0"}, {Name: "latest"}, {Name: "v0.10.0"}, {Name: "v0.2.0"}, {Name: "v1"}})
	if !ok || tag.Name != "v0.10.0" {
		t.Errorf("last tag = %q, %v, want v0.10.0", tag.Name, ok)
	}
	if _, ok := coreapi.LastReleaseTag([]model.Tag{{Name: "latest"}, {Name: "v1"}}); ok {
		t.Error("a tag that is no release version was a release")
	}
}

// TestThePreviousBundleIsReadAtTheLastTagAndAFirstReleaseTakesNone: the
// previous release's bundle is read from the highest tag's own tree, held to
// its digest list; a first release reads no tag and holds no previous bundle.
func TestThePreviousBundleIsReadAtTheLastTagAndAFirstReleaseTakesNone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	old, _ := parentRelease("{}\n")
	last, hash := parentRelease(standIn(t))
	taggedAt(w, root, map[string]map[string]string{"v0.8.0": old, "v0.9.0": last})
	d, err := coreapi.ReleaseInputs(ctx, w.Ports(), releaseAsk(w), root, houseBook(hash), false)
	if err != nil {
		t.Fatal(err)
	}
	if d.First || d.Previous == nil || d.Previous.Release.Version != "0.9.0" || d.Previous.Book.Identity.Name != parentSource {
		t.Errorf("previous = %+v, first = %v, want the bundle of 0.9.0", d.Previous, d.First)
	}

	// This world holds no repository, so a read of a tag would fail.
	fw, froot := completed(t)
	d, err = coreapi.ReleaseInputs(ctx, fw.Ports(), releaseAsk(fw), froot, houseBook(hash), true)
	if err != nil || !d.First || d.Previous != nil {
		t.Errorf("a first release: %+v, err %v, want first and no previous bundle", d, err)
	}
}

// TestAReleaseThatIsNotTheFirstIsRefusedWithoutALastTagOrWithAChangedBundle:
// each refusal is named, and says what to mend.
func TestAReleaseThatIsNotTheFirstIsRefusedWithoutALastTagOrWithAChangedBundle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	last, hash := parentRelease(standIn(t))
	changed := map[string]string{}
	for k, v := range last {
		changed[k] = v
	}
	changed[coreapi.BundlePath] += "\n"
	for name, tc := range map[string]struct {
		tags map[string]map[string]string
		want string
	}{
		"no tag":           {map[string]map[string]string{}, "holds no release tag"},
		"only a non tag":   {map[string]map[string]string{"latest": last}, "holds no release tag"},
		"no digest list":   {map[string]map[string]string{"v0.9.0": {coreapi.BundlePath: last[coreapi.BundlePath]}}, "so its bundle is not held to a digest"},
		"a changed bundle": {map[string]map[string]string{"v0.9.0": changed}, "has the digest"},
		"another version":  {map[string]map[string]string{"v0.9.1": last}, "says it is release 0.9.0"},
	} {
		w, root := completed(t)
		taggedAt(w, root, tc.tags)
		_, err := coreapi.ReleaseInputs(ctx, w.Ports(), releaseAsk(w), root, houseBook(hash), false)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one naming %q", name, err, tc.want)
		}
	}
}

// TestARuleMapTowardARulebookIsReadAsAPinnedReleaseIsAndRefusedUnlessHeld:
// the toward-rulebook is read through the pinned-release path from the
// cache, so a digest that does not match is refused; one rulebook.yaml pins
// no name for is refused as not held, naming the pin to add.
func TestARuleMapTowardARulebookIsReadAsAPinnedReleaseIsAndRefusedUnlessHeld(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	_, hash := parentRelease(standIn(t))
	d, err := coreapi.ReleaseInputs(ctx, w.Ports(), releaseAsk(w), root, houseBook(hash, parentSource, parentSource), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Toward) != 1 || d.Toward[0].Book.Identity.Name != parentSource {
		t.Errorf("toward = %+v, want the parent once", d.Toward)
	}

	_, err = coreapi.ReleaseInputs(ctx, w.Ports(), releaseAsk(w), root, houseBook(hash, "other-book"), true)
	if err == nil || !strings.Contains(err.Error(), "not held") {
		t.Errorf("an unpinned toward: err = %v, want one saying it is not held", err)
	}

	bw, broot := completed(t)
	_, err = coreapi.ReleaseInputs(ctx, bw.Ports(), releaseAsk(bw), broot, houseBook("sha256:"+strings.Repeat("0", 64), parentSource), true)
	if err == nil || !strings.Contains(err.Error(), parentSource) {
		t.Errorf("a digest that is not the release's: err = %v, want a refusal naming the pin", err)
	}
}
