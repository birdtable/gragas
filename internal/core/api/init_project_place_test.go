package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const placedBody = "rules:\n  wrap: error\n"

// placeRelease is the stand-in release with the files ships as its own, each
// listed with the digest of listed[path] when it is set and of its bytes
// otherwise.
func placeRelease(t *testing.T, ships, listed map[string]string) map[string]string {
	t.Helper()
	bundle := standIn(t)
	files := map[string]string{coreapi.BundlePath: bundle}
	entries := []release.Entry{{Path: coreapi.BundlePath, Digest: digest.Hex([]byte(bundle))}}
	for p, b := range ships {
		files[p] = b
		if d, ok := listed[p]; ok {
			b = d
		}
		entries = append(entries, release.Entry{Path: p, Digest: digest.Hex([]byte(b))})
	}
	slices.SortFunc(entries, func(a, b release.Entry) int { return strings.Compare(a.Path, b.Path) })
	list := release.MarshalList(release.List{Format: model.FormatVersion, Contract: model.ContractVersion, Files: entries})
	files[release.ListPath] = string(list)
	return files
}

// placeInitWorld is projectInitWorld over a release that ships ships, the
// form's wiring placing placed.
func placeInitWorld(t *testing.T, ships, listed map[string]string, placed ...model.WiringPlaced) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	tag := placeRelease(t, ships, listed)
	scratch := porttest.NewWorld(t)
	scratch.SeedRelease(bookFrom, "v0.9.0", tag)
	book, err := scratch.Ports().Remote.Fetch(t.Context(), bookFrom, "v0.9.0")
	if err != nil {
		t.Fatal(err)
	}
	hash, err := scratch.Ports().Remote.Sum(t.Context(), book)
	if err != nil {
		t.Fatal(err)
	}
	w := porttest.NewWorld(t)
	w.SeedSchemas("v1/document-bundle.schema.json")
	w.SeedAssets(realContractSchemas(t))
	w.Instant(time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))
	w.Seed(releasesCache, nil)
	w.SeedRelease(bookFrom, "v0.9.0", tag)
	root := w.Seed("proj", map[string]string{"AGENTS.md": "# agents\n", "package.json": "{}\n"})
	f := coreapi.ProjectInit{Rulebook: "fixture-parent", Source: bookFrom, Version: "0.9.0", ContentHash: hash, Parts: []string{"base"}}
	f.Wiring = model.ProjectWiring{Placed: placed}
	return w, root, f
}

func vetterPlaced() model.WiringPlaced {
	return model.WiringPlaced{Tool: "vetter", Path: ".gragas/presets/vetter/vetter.yml"}
}

// everyFile is each file below dir of root, by path, with its text.
func everyFile(t *testing.T, w *porttest.World, root model.Root, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	es, err := w.Ports().Tree.List(root, dir, model.Every)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range es {
		if e.Dir {
			maps.Copy(out, everyFile(t, w, root, e.Path))
			continue
		}
		out[e.Path], _ = w.File(root, e.Path)
	}
	return out
}

// TestProjectInitPlacesTheFileAsTheReleaseShipsItAndLocksItsDigest: on a yes
// the file the wiring places is written below .gragas/presets/<tool>/ with
// the release's bytes, the lock's copied list holds its path and digest, the
// plan names it, and no file outside .gragas/ changes. Planted failure: the
// file written elsewhere, its digest left out of the lock, or a project file
// touched.
func TestProjectInitPlacesTheFileAsTheReleaseShipsItAndLocksItsDigest(t *testing.T) {
	t.Parallel()
	w, root, f := placeInitWorld(t, map[string]string{"presets/vetter/vetter.yml": placedBody}, nil, vetterPlaced())
	before := everyFile(t, w, root, "")
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("outcome = %+v", out)
	}
	if got, ok := w.File(root, ".gragas/presets/vetter/vetter.yml"); !ok || got != placedBody {
		t.Errorf("the placed file = %q, %v; want the release's bytes", got, ok)
	}
	lockText, _ := w.File(root, ".gragas/lock.yaml")
	lock, err := project.ParseLock(".gragas/lock.yaml", []byte(lockText))
	if err != nil {
		t.Fatal(err)
	}
	want := model.Digested{Name: ".gragas/presets/vetter/vetter.yml", Digest: digest.Prefixed([]byte(placedBody))}
	if !slices.Contains(lock.Copied, want) {
		t.Errorf("the lock's copied = %+v; want %+v", lock.Copied, want)
	}
	after := everyFile(t, w, root, "")
	for p, b := range after {
		if !strings.HasPrefix(p, ".gragas/") && before[p] != b {
			t.Errorf("init changed %s, outside .gragas/", p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			t.Errorf("init removed %s", p)
		}
	}
	if !planNames(out.Plan, ".gragas/presets/vetter/vetter.yml") {
		t.Errorf("the plan does not name the placed file: %+v", out.Plan.Sections)
	}
}

// planNames says whether a section of the plan names path.
func planNames(pl model.Plan, path string) bool {
	for _, s := range pl.Sections {
		for _, l := range s.Lines {
			if strings.Contains(l, path) {
				return true
			}
		}
	}
	return false
}

// TestProjectInitPlacesNothingWithoutAYes: a run without the yes names the
// file it would place and writes nothing. Planted failure: the file written
// by the preview.
func TestProjectInitPlacesNothingWithoutAYes(t *testing.T) {
	t.Parallel()
	w, root, f := placeInitWorld(t, map[string]string{"presets/vetter/vetter.yml": placedBody}, nil, vetterPlaced())
	before := everyFile(t, w, root, "")
	pl, _ := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !planNames(pl.Plan, ".gragas/presets/vetter/vetter.yml") {
		t.Errorf("the plan does not name the file it places: %+v", pl)
	}
	if after := everyFile(t, w, root, ""); len(after) != len(before) {
		t.Errorf("a plan wrote %v", after)
	}
}

// TestProjectInitRefusesAFileToPlaceItCannotHoldToTheRelease: a path that is
// not one name below .gragas/presets/<tool>/, a file the release does not
// list, and one whose bytes are not the ones listed are each refused, and
// nothing is written. Planted failure: any of them placed.
func TestProjectInitRefusesAFileToPlaceItCannotHoldToTheRelease(t *testing.T) {
	t.Parallel()
	ships := map[string]string{"presets/vetter/vetter.yml": placedBody}
	for _, c := range []struct {
		name   string
		listed map[string]string
		placed model.WiringPlaced
		said   string
	}{
		{"a project file", nil, model.WiringPlaced{Tool: "vetter", Path: "AGENTS.md"}, "not one name below"},
		{"a path that climbs", nil, model.WiringPlaced{Tool: "vetter", Path: ".gragas/presets/vetter/../../../AGENTS.md"}, "not one name below"},
		{"a tool that climbs", nil, model.WiringPlaced{Tool: "..", Path: ".gragas/presets/../pin.yaml"}, "not one name below"},
		{"a second folder", nil, model.WiringPlaced{Tool: "vetter", Path: ".gragas/presets/vetter/a/vetter.yml"}, "not one name below"},
		{"another tool's folder", nil, model.WiringPlaced{Tool: "other", Path: ".gragas/presets/vetter/vetter.yml"}, "not one name below"},
		{"a file the release does not ship", nil, model.WiringPlaced{Tool: "vetter", Path: ".gragas/presets/vetter/other.yml"}, "ships no"},
		{"bytes that are not the ones listed", map[string]string{"presets/vetter/vetter.yml": "other bytes\n"}, vetterPlaced(), "file-changed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, root, f := placeInitWorld(t, ships, c.listed, c.placed)
			before := everyFile(t, w, root, "")
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word == model.Done || out.Cause == nil || !strings.Contains(out.Cause.Error(), c.said) {
				t.Errorf("outcome = %+v; want refused saying %q", out, c.said)
			}
			if after := everyFile(t, w, root, ""); len(after) != len(before) {
				t.Errorf("a refused init wrote %v", after)
			}
		})
	}
}

// TestProjectInitFollowsNoLinkToPlaceAFile: where .gragas/presets is a link
// to a folder outside the project, the placed file is refused at the write
// and nothing is written through the link. Planted failure: a write that
// follows it.
func TestProjectInitFollowsNoLinkToPlaceAFile(t *testing.T) {
	t.Parallel()
	w, root, f := placeInitWorld(t, map[string]string{"presets/vetter/vetter.yml": placedBody}, nil, vetterPlaced())
	away := w.Seed("away", map[string]string{"keep": ""})
	w.Link(root, ".gragas/presets", "../../away")
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word == model.Done || out.Cause == nil || !strings.Contains(out.Cause.Error(), "no link is followed") {
		t.Errorf("outcome = %+v; want the link refused", out)
	}
	if got := everyFile(t, w, away, ""); len(got) != 1 {
		t.Errorf("a file was written through the link: %v", got)
	}
}

// TestAFileToPlaceIsHeldToItsDigestAtTheWrite: a release whose copy in the
// cache changed after it was held to its hash gives no file to place: the
// bytes read at the write are held again to the digest the list states, and
// nothing is given. Planted failure: the bytes placed as read.
func TestAFileToPlaceIsHeldToItsDigestAtTheWrite(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	rel := w.Seed("rel", map[string]string{"presets/vetter/vetter.yml": "changed in the cache\n"})
	got := release.Fetched{Root: rel, List: release.List{Files: []release.Entry{
		{Path: "presets/vetter/vetter.yml", Digest: digest.Hex([]byte(placedBody))},
	}}}
	targets, copied, err := coreapi.PlaceFiles(w.Ports().Tree, got, []model.WiringPlaced{vetterPlaced()})
	if err == nil || !strings.Contains(err.Error(), "not the file its list states") || len(targets) != 0 || len(copied) != 0 {
		t.Errorf("got %d targets, %v; want the changed copy refused", len(targets), err)
	}
	got.Root = w.Seed("rel-as-listed", map[string]string{"presets/vetter/vetter.yml": placedBody})
	if targets, copied, err = coreapi.PlaceFiles(w.Ports().Tree, got, []model.WiringPlaced{vetterPlaced()}); err != nil || len(targets) != 1 || copied[0].Digest != digest.Prefixed([]byte(placedBody)) {
		t.Errorf("the listed bytes: %d targets, %+v, %v; want one, at its digest", len(targets), copied, err)
	}
}
