package coreapi_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// taggedAt seeds root as a repository holding each tag's release files, each
// tag annotated with the fingerprint of its files.
func taggedAt(w *porttest.World, root model.Root, tags map[string]map[string]string) {
	revs := map[string]porttest.Rev{}
	for name, files := range tags {
		revs[name] = porttest.Rev{Commit: "c-" + name, Files: files}
		// The release is read from the repository's own source, as a pinned one is.
		w.SeedAnnotatedRelease(string(root), name, "release", files)
	}
	w.SeedRepo(root, porttest.Repo{Tags: revs})
}

// taggedWith is taggedAt of one tag whose files are not the ones its message's
// fingerprint is of: files are fetched, and the message gives the fingerprint
// of stated.
func taggedWith(w *porttest.World, root model.Root, tag string, files, stated map[string]string) {
	w.SeedRelease(string(root), tag, files)
	w.SeedTag(string(root), tag, strings.Repeat("a", 40), porttest.TagMessage("release", strings.TrimPrefix(tag, "v"), porttest.TreeSum(stated)))
	w.SeedRepo(root, porttest.Repo{Tags: map[string]porttest.Rev{tag: {Commit: "c-" + tag, Files: files}}})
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
// the fingerprint its annotated tag states; a first release reads no tag and holds no previous bundle.
func TestThePreviousBundleIsReadAtTheLastTagAndAFirstReleaseTakesNone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	w, root := completed(t)
	old, _ := parentRelease("{}\n")
	last, _ := parentRelease(standIn(t))
	taggedAt(w, root, map[string]map[string]string{"v0.8.0": old, "v0.9.0": last})
	prev, err := coreapi.PreviousFor(ctx, w.Ports(), releaseAsk(w), root, false)
	if err != nil {
		t.Fatal(err)
	}
	if prev == nil || prev.Release.Version != "0.9.0" || prev.Book.Identity.Name != parentSource {
		t.Errorf("previous = %+v, want the bundle of 0.9.0", prev)
	}

	// This world holds no repository, so a read of a tag would fail.
	fw, froot := completed(t)
	prev, err = coreapi.PreviousFor(ctx, fw.Ports(), releaseAsk(fw), froot, true)
	if err != nil || prev != nil {
		t.Errorf("a first release: %+v, err %v, want no previous bundle", prev, err)
	}
}

// TestAReleaseThatIsNotTheFirstIsRefusedWithoutALastTagOrWithAChangedBundle:
// each refusal is named, and says what to mend: a tag whose files are not the
// fingerprint its message states, and a lightweight one, are refused.
func TestAReleaseThatIsNotTheFirstIsRefusedWithoutALastTagOrWithAChangedBundle(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	last, _ := parentRelease(standIn(t))
	changed := map[string]string{}
	maps.Copy(changed, last)
	changed[coreapi.BundlePath] += "\n"
	for name, tc := range map[string]struct {
		tags map[string]map[string]string
		want string
	}{
		"no tag":            {map[string]map[string]string{}, "holds no release tag"},
		"only a non tag":    {map[string]map[string]string{"latest": last}, "holds no release tag"},
		"another version":   {map[string]map[string]string{"v0.9.1": last}, "says it is release 0.9.0"},
		"a changed bundle":  {nil, "the tag's message gives"},
		"a lightweight tag": {nil, "is a lightweight tag"},
	} {
		w, root := completed(t)
		switch name {
		case "a changed bundle":
			taggedWith(w, root, "v0.9.0", changed, last)
		case "a lightweight tag":
			w.SeedRelease(string(root), "v0.9.0", last)
			w.SeedRepo(root, porttest.Repo{Tags: map[string]porttest.Rev{"v0.9.0": {Commit: "c-v0.9.0", Files: last}}})
		default:
			taggedAt(w, root, tc.tags)
		}
		_, err := coreapi.PreviousFor(ctx, w.Ports(), releaseAsk(w), root, false)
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
	w, _ := completed(t)
	_, hash := parentRelease(standIn(t))
	toward, err := coreapi.TowardBooks(ctx, w.Ports(), releaseAsk(w), houseBook(hash, parentSource, parentSource))
	if err != nil {
		t.Fatal(err)
	}
	if len(toward) != 1 || toward[0].Book.Identity.Name != parentSource {
		t.Errorf("toward = %+v, want the parent once", toward)
	}

	_, err = coreapi.TowardBooks(ctx, w.Ports(), releaseAsk(w), houseBook(hash, "other-book"))
	if err == nil || !strings.Contains(err.Error(), "not held") {
		t.Errorf("an unpinned toward: err = %v, want one saying it is not held", err)
	}

	bw, _ := completed(t)
	_, err = coreapi.TowardBooks(ctx, bw.Ports(), releaseAsk(bw), houseBook("sha256:"+strings.Repeat("0", 64), parentSource))
	if err == nil || !strings.Contains(err.Error(), parentSource) {
		t.Errorf("a digest that is not the release's: err = %v, want a refusal naming the pin", err)
	}
}
