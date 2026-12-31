package coreapi_test

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// shippedRelease is a world whose releases cache holds a release that ships
// more, the pin's words that name it, and what reads it. The folder /proj has
// no pin.
func shippedRelease(t *testing.T, more map[string]string) (*porttest.World, model.NamedRelease, coreapi.Releases) {
	t.Helper()
	w, l, a := releasePinFrom(t, bookFrom, func(*model.Book) {}, more)
	return w, model.NamedRelease{Source: l.Pin.Source, Version: l.Pin.Version, ContentHash: l.Records.Lock.First().Fingerprint}, a.Releases
}

// approvedNow says whether this machine approves d.
func approvedNow(t *testing.T, w *porttest.World, d string) bool {
	t.Helper()
	ok, err := w.Ports().Trust.Approved(t.Context(), model.Digest(d))
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// TestAReleaseIsApprovedBeforeAProjectPinsIt: the plugins of a release the
// folder does not pin are shown from the releases cache, each with the digest
// of the files the release ships, and approved for the one digest over them.
// Asked again they are approved already, and the digest is the same.
//
// Risk: a project's first plan needs a plugin that nothing can approve yet.
// Planted: the plugins listed from the folder's lock.
func TestAReleaseIsApprovedBeforeAProjectPinsIt(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	w, from, rs := shippedRelease(t, ships)
	shown, err := coreapi.PluginReleaseApprovals(t.Context(), w.Ports(), "/proj", from, rs)
	if err != nil || len(shown) != 1 || shown[0].Name != "zed" || shown[0].Version != "1.0.0" || string(shown[0].Digest) != sum || shown[0].Approved {
		t.Fatalf("PluginReleaseApprovals = %+v, %v; want zed 1.0.0 as %s, not approved", shown, err, sum)
	}
	if approvedNow(t, w, sum) {
		t.Fatal("the plan approved the plugin")
	}
	rows := rowsOf(t, shown)
	got, err := coreapi.PluginReleaseApprove(t.Context(), w.Ports(), "/proj", from, rs, rows)
	if err != nil || len(got) != 1 || !approvedNow(t, w, sum) {
		t.Fatalf("PluginReleaseApprove = %+v, %v; want zed approved", got, err)
	}
	again, err := coreapi.PluginReleaseApprovals(t.Context(), w.Ports(), "/proj", from, rs)
	if err != nil || len(again) != 1 || !again[0].Approved || rowsOf(t, again) != rows {
		t.Errorf("asked again = %+v, %v; want zed approved, under the same digest", again, err)
	}
}

// TestAReleaseIsApprovedOnlyForItsOwnDigest: no digest, the bundle's own and
// the digest of no plugin each approve nothing of the release.
//
// Risk: a yes given to one release counts for another. Planted: the digest
// given is not compared.
func TestAReleaseIsApprovedOnlyForItsOwnDigest(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	w, from, rs := shippedRelease(t, ships)
	for name, given := range map[string]model.Digest{"none": "", "the bundle's own": model.Digest(sum), "no plugin's": rowsOf(t, nil)} {
		got, err := coreapi.PluginReleaseApprove(t.Context(), w.Ports(), "/proj", from, rs, given)
		if !errors.Is(err, coreapi.ErrRowsDigest) || len(got) != 0 || approvedNow(t, w, sum) {
			t.Errorf("%s: PluginReleaseApprove = %+v, %v; want ErrRowsDigest and nothing approved", name, got, err)
		}
	}
}

// TestAReleaseWithOneRefusedPluginIsApprovedForNone: one bundle of the release
// that is refused leaves the others unapproved, whatever digest is given.
//
// Risk: half a release approved. Planted: each plugin approved as it is read.
func TestAReleaseWithOneRefusedPluginIsApprovedForNone(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	ships["plugins/later/1.0.0/plugin.json"] = string(ownManifest("later", "1.0.0"))
	ships["plugins/later/1.0.0/plugin.wasm"] = "not the module the manifest names"
	w, from, rs := shippedRelease(t, ships)
	right := rowsOf(t, []model.PluginApproval{{Name: "zed", Version: "1.0.0", Digest: model.Digest(sum)}})
	if _, err := coreapi.PluginReleaseApprovals(t.Context(), w.Ports(), "/proj", from, rs); !errors.Is(err, coreapi.ErrReleaseNamed) || !strings.Contains(err.Error(), "plugins/later/1.0.0") {
		t.Errorf("PluginReleaseApprovals = %v, want ErrReleaseNamed naming plugins/later/1.0.0", err)
	}
	got, err := coreapi.PluginReleaseApprove(t.Context(), w.Ports(), "/proj", from, rs, right)
	if !errors.Is(err, coreapi.ErrReleaseNamed) || !coreapi.PluginRefused(err) || len(got) != 0 || approvedNow(t, w, sum) {
		t.Errorf("PluginReleaseApprove = %+v, %v; want ErrReleaseNamed and nothing approved", got, err)
	}
}

// TestAReleaseIsNamedByItsHash: with no content hash, with one of another form
// and with words that name no release nothing is read, and with the hash of
// another tree the copy is refused. None of them shows a plugin.
//
// Risk: a release approved as whatever the cache holds under its version.
// Planted: the hash taken from the copy where none is given.
func TestAReleaseIsNamedByItsHash(t *testing.T) {
	t.Parallel()
	ships, _ := shippedZed()
	w, from, rs := shippedRelease(t, ships)
	for name, edit := range map[string]func(*model.NamedRelease){
		"no hash":              func(f *model.NamedRelease) { f.ContentHash = "" },
		"a hash of other form": func(f *model.NamedRelease) { f.ContentHash = "sha256:" + strings.Repeat("0", 64) },
		"another tree's hash":  func(f *model.NamedRelease) { f.ContentHash = from.ContentHash[:3] + strings.Repeat("0", 64) },
		"no source":            func(f *model.NamedRelease) { f.Source = "" },
		"no whole version":     func(f *model.NamedRelease) { f.Version = "v0.9" },
	} {
		f := from
		edit(&f)
		if shown, err := coreapi.PluginReleaseApprovals(t.Context(), w.Ports(), "/proj", f, rs); !errors.Is(err, coreapi.ErrReleaseNamed) || !coreapi.PluginRefused(err) || len(shown) != 0 {
			t.Errorf("%s: PluginReleaseApprovals = %+v, %v; want ErrReleaseNamed", name, shown, err)
		}
	}
}

// TestApproveHidesAListedNameInARefusedHash: a content hash that is refused for
// its form is said with the names list laid on it whole, before it is cut, by
// both steps; under a list that cannot be read none of it is said.
//
// Risk: a listed name typed as a hash is shown.
func TestApproveHidesAListedNameInARefusedHash(t *testing.T) {
	t.Parallel()
	names := filepath.Join(testenv.TempDir(t), "names")
	long := "t2:" + strings.Repeat("a", 66) + " zorbquux quux"
	for name, c := range map[string]struct{ list, hash string }{
		"a listed word":              {"^zorbquux$\n", "t2:zorbquux"},
		"a listed name over the cut": {"^zorbquux quux$\n", long},
		"a list that is unread":      {"(\n", "t2:zorbquux"},
	} {
		w, from, rs := shippedRelease(t, nil)
		w.SeedOutside(names, c.list)
		from.ContentHash = c.hash
		rs.Say = coreapi.SayBeforeCut(w.Ports().Owned, names)
		_, shows := coreapi.PluginReleaseApprovals(t.Context(), w.Ports(), "/proj", from, rs)
		_, records := coreapi.PluginReleaseApprove(t.Context(), w.Ports(), "/proj", from, rs, "")
		for step, err := range map[string]error{"show": shows, "record": records} {
			if said := allSaid(err); !errors.Is(err, coreapi.ErrReleaseNamed) || !strings.Contains(said, "which is no content hash") || strings.Contains(said, "zorbquux") {
				t.Errorf("%s, %s: says %q, want the hash refused and the name hidden", name, step, said)
			}
		}
	}
}

// TestAReleaseThatIsNotHereIsNotReady: a release the cache does not hold is
// not fetched, and is not ready; so is any where no cache folder is set.
//
// Risk: an approval reaches the network. Planted: the release fetched.
func TestAReleaseThatIsNotHereIsNotReady(t *testing.T) {
	t.Parallel()
	ships, _ := shippedZed()
	w, from, rs := shippedRelease(t, ships)
	other := from
	other.Version = "0.9.9"
	if _, err := coreapi.PluginReleaseApprovals(t.Context(), w.Ports(), "/proj", other, rs); !errors.Is(err, coreapi.ErrNotReady) || coreapi.PluginRefused(err) || !strings.Contains(err.Error(), "0.9.9") {
		t.Errorf("a release not in the cache: %v, want ErrNotReady naming 0.9.9", err)
	}
	rs.Cache = ""
	if _, err := coreapi.PluginReleaseApprovals(t.Context(), w.Ports(), "/proj", from, rs); !errors.Is(err, coreapi.ErrNotReady) {
		t.Errorf("no cache folder: %v, want ErrNotReady", err)
	}
}

// TestAReleaseOfNoPluginHasNothingToApprove: a release that ships none shows
// none, and a digest given for it is refused.
//
// Risk: a line kept from another release ends well. Planted: the empty release
// answered before the digest is looked at.
func TestAReleaseOfNoPluginHasNothingToApprove(t *testing.T) {
	t.Parallel()
	w, from, rs := shippedRelease(t, nil)
	if shown, err := coreapi.PluginReleaseApprovals(t.Context(), w.Ports(), "/proj", from, rs); err != nil || len(shown) != 0 {
		t.Errorf("PluginReleaseApprovals = %+v, %v; want none", shown, err)
	}
	if _, err := coreapi.PluginReleaseApprove(t.Context(), w.Ports(), "/proj", from, rs, rowsOf(t, nil)); !errors.Is(err, coreapi.ErrRowsDigest) {
		t.Errorf("PluginReleaseApprove = %v, want ErrRowsDigest", err)
	}
}
