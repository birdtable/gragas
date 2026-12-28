package coreapi_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// approveFrom is the source of the release these tests approve.
const approveFrom = "/versions"

// filledRelease is a world whose releases cache holds release 1.2.0 of
// fixture-parent, which ships zed, as an install filled it and in no other way.
// asked counts what its source is asked.
type filledRelease struct {
	*porttest.World
	from  model.NamedRelease
	files map[string]string
	root  model.Root
	asked *sourceAsked
	// zed is the digest of the plugin it ships.
	zed string
}

func filledReleaseOf(t *testing.T) *filledRelease {
	t.Helper()
	ships, zed := shippedZed()
	files := maps.Clone(upRelease(t, "1.2.0"))
	maps.Copy(files, ships)
	w := porttest.NewWorld(t)
	w.Seed("/proj", map[string]string{})
	w.Seed(releasesCache, nil)
	sum := porttest.TreeSum(files)
	w.SeedAnnotatedRelease(approveFrom, "v1.2.0", "fixture-parent", files)
	root, err := w.Ports().Medium.Fill(t.Context(), sum, func(put func(string, []byte) error) error {
		for at, text := range files {
			if err := put(at, []byte(text)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return &filledRelease{World: w, files: files, root: root, zed: zed,
		from:  model.NamedRelease{Source: approveFrom, Version: "1.2.0", ContentHash: sum},
		asked: &sourceAsked{Medium: w.Ports().Medium, of: map[string]int{}}}
}

// ports are the world's, with the source counted.
func (f *filledRelease) ports() port.Ports {
	p := f.Ports()
	p.Medium = f.asked
	return p
}

// show is what the step that shows answers.
func (f *filledRelease) show(t *testing.T) ([]model.PluginApproval, error) {
	t.Helper()
	return coreapi.PluginReleaseApprovals(t.Context(), f.ports(), "/proj", f.from, coreapi.Releases{Cache: releasesCache})
}

// record is what the step that records answers, given the right digest.
func (f *filledRelease) record(t *testing.T) ([]model.PluginApproval, error) {
	t.Helper()
	rows := rowsOf(t, []model.PluginApproval{{Name: "zed", Version: "1.0.0", Digest: model.Digest(f.zed)}})
	return coreapi.PluginReleaseApprove(t.Context(), f.ports(), "/proj", f.from, coreapi.Releases{Cache: releasesCache}, rows)
}

// TestApproveReadsAFilledCopyHeldToTheTypedHash: a release that is here only as
// an install filled it is shown and approved, once its tag states the hash
// given. Each step asks for that one tag and for no file, and what is shown says
// where the copy came from. A fetched copy asks nothing and says nothing.
//
// Risk: a person who installed the package has no way to approve its plugins, or
// approves them without a word on where they came from. Planted: the filled copy
// not looked for, sayCopy left out, and the filled copy read first.
func TestApproveReadsAFilledCopyHeldToTheTypedHash(t *testing.T) {
	t.Parallel()
	f := filledReleaseOf(t)
	shown, err := f.show(t)
	if err != nil || len(shown) != 1 || string(shown[0].Digest) != f.zed || shown[0].Approved {
		t.Fatalf("PluginReleaseApprovals = %+v, %v; want zed as %s, not approved", shown, err, f.zed)
	}
	if !strings.Contains(shown[0].Copy, "installed package") || !strings.Contains(shown[0].Copy, "tag of its source") {
		t.Errorf("the approval says %q of the copy; want the installed package and the tag", shown[0].Copy)
	}
	if got, err := f.record(t); err != nil || len(got) != 1 || !approvedNow(t, f.World, f.zed) {
		t.Fatalf("PluginReleaseApprove = %+v, %v; want zed approved", got, err)
	}
	if f.asked.of["tag"] != 2 || f.asked.of["release"] != 0 {
		t.Errorf("the source was asked for %d tags and %d releases; want one tag for each step and no release", f.asked.of["tag"], f.asked.of["release"])
	}
	if _, err := releasedRoot(t.Context(), f.Ports().Medium, approveFrom, "v1.2.0"); err != nil {
		t.Fatal(err)
	}
	if again, err := f.show(t); err != nil || len(again) != 1 || again[0].Copy != "" || f.asked.of["tag"] != 2 {
		t.Errorf("beside a fetched copy = %+v, %v, %d tags asked; want no word of a copy and no further ask", again, err, f.asked.of["tag"])
	}
}

// TestApproveAsksTheTagBeforeAFilledCopyIsShown: nothing of a filled copy is
// shown or recorded, by either step, where the tag of its version is silent, is
// out of reach, states another hash or names another rulebook, where the copy
// was changed, and where a fetched copy beside it was. The first two are not
// ready and say how the release is fetched; the others are refused. No name the
// tag or the copy gives is said.
//
// Risk: whoever writes a pull request supplies the package and the line with its
// hash, and a person approves what no source released. Planted: the ask left
// out, each of its ends taken for a yes, and a changed fetched copy passed over.
func TestApproveAsksTheTagBeforeAFilledCopyIsShown(t *testing.T) {
	t.Parallel()
	commit := strings.Repeat("c", 40)
	for name, c := range map[string]struct {
		make    func(t *testing.T, f *filledRelease)
		refused bool
		says    string
		tags    int
	}{
		"a silent tag": {says: "states no fingerprint", tags: 2, make: func(_ *testing.T, f *filledRelease) {
			f.SeedTag(approveFrom, "v1.2.0", commit, "a tag\n")
		}},
		"the source is away": {says: "did not confirm it", make: func(_ *testing.T, f *filledRelease) {
			f.asked.Medium = noTags{f.asked.Medium}
		}},
		"another hash": {refused: true, says: "states another content hash", tags: 2, make: func(_ *testing.T, f *filledRelease) {
			f.SeedTag(approveFrom, "v1.2.0", commit, porttest.TagMessage("fixture-parent", "1.2.0", "t2:"+strings.Repeat("d", 64)))
		}},
		"another rulebook": {refused: true, says: "is not this release's", tags: 2, make: func(_ *testing.T, f *filledRelease) {
			f.SeedTag(approveFrom, "v1.2.0", commit, porttest.TagMessage("another-book", "1.2.0", f.from.ContentHash))
		}},
		"the copy was changed": {refused: true, says: f0Hash, make: func(_ *testing.T, f *filledRelease) {
			f.Seed(string(f.root), map[string]string{"package.json": f.files["package.json"] + "\n"})
		}},
		"a fetched copy was changed": {refused: true, says: f0Hash, make: func(t *testing.T, f *filledRelease) {
			t.Helper()
			root, err := releasedRoot(t.Context(), f.Ports().Medium, approveFrom, "v1.2.0")
			if err != nil {
				t.Fatal(err)
			}
			f.Seed(string(root), map[string]string{"package.json": f.files["package.json"] + "\n"})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := filledReleaseOf(t)
			c.make(t, f)
			for step, run := range map[string]func(*testing.T) ([]model.PluginApproval, error){"show": f.show, "record": f.record} {
				got, err := run(t)
				if err == nil || len(got) != 0 {
					t.Fatalf("%s = %+v, %v; want nothing shown and an error", step, got, err)
				}
				if coreapi.PluginRefused(err) != c.refused || errors.Is(err, coreapi.ErrNotReady) == c.refused || !strings.Contains(err.Error(), c.says) {
					t.Errorf("%s: %v; want refused %t, saying %q", step, err, c.refused, c.says)
				}
				if strings.Contains(err.Error(), "another-book") || strings.Contains(err.Error(), "fixture-parent") || strings.Contains(err.Error(), "not in the releases cache") {
					t.Errorf("%s says a name of the copy or its tag, or that no copy is here: %v", step, err)
				}
				if next, ok := coreapi.PluginNext(err); !c.refused && (!ok || !coreapi.PluginProse(err) || !strings.Contains(next, "gragas fetch --apply")) {
					t.Errorf("%s: what to do is %q; want how the release is fetched, in words", step, next)
				}
			}
			if approvedNow(t, f.World, f.zed) || f.asked.of["release"] != 0 {
				t.Errorf("zed was approved, or the source was asked for %d releases", f.asked.of["release"])
			}
			if name != "the source is away" && f.asked.of["tag"] != c.tags {
				t.Errorf("the source was asked for %d tags over the two steps; want %d", f.asked.of["tag"], c.tags)
			}
		})
	}
}

// f0Hash is a word every refusal of a changed copy has.
const f0Hash = "t2:"
