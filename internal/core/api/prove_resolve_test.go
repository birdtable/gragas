package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// resolvingWorld is the prove world whose stand-in names resolve_from and pins
// two packages in its install line, with the package.json files of installed
// below the root, and the files of raw as they are.
func resolvingWorld(t *testing.T, installed map[string]string, raw ...map[string]string) proveWorld {
	t.Helper()
	more := map[string]string{}
	for name, version := range installed {
		more["node_modules/"+name+"/package.json"] = `{"name": "` + name + `", "version": "` + version + `"}`
	}
	for _, files := range raw {
		maps.Copy(more, files)
	}
	pw := newProveWorldOf(t, proveBookValue(), more)
	p := pw.standin
	p.Facts.ResolveFrom = new("node_modules")
	p.Facts.Wiring = &plugin.Wiring{Install: []string{"npm", "install", "--save-exact", "lint-a@2.5.0", "typescript@6.0.3"}}
	return pw
}

// TestProveLinksTheResolveFromFolderIntoEveryScratchFolder: a tool's config
// imports its plugins from the manifest's resolve_from, so both sides of a
// batch have it linked, at the isolated level asked, and nothing else is.
func TestProveLinksTheResolveFromFolderIntoEveryScratchFolder(t *testing.T) {
	t.Parallel()
	pw := resolvingWorld(t, map[string]string{"lint-a": "2.5.0", "typescript": "6.0.3"})
	got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || len(got.Cells) != 1 || got.Cells[0].Result != model.TruthPass {
		t.Fatalf("got %+v, want done with one passing cell", got)
	}
	want := model.Link{Path: "node_modules", Dir: string(pw.root) + "/node_modules"}
	linked := 0
	for _, pr := range pw.w.Prepared {
		if len(pr.Fixtures) == 0 {
			continue
		}
		linked++
		if pr.Resolve != want || pr.Level != model.Isolated {
			t.Errorf("a side was prepared at %s with %+v, want isolated with %+v", pr.Level, pr.Resolve, want)
		}
	}
	if linked != 2 {
		t.Errorf("%d sides prepared, want 2", linked)
	}
}

// TestProveRefusesAPinnedPackageThatIsNotAsPinned: a package the install line
// pins that is missing, or is at another version, is refused by name before
// anything runs, since a cell proven beside it would be keyed by a lie.
func TestProveRefusesAPinnedPackageThatIsNotAsPinned(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		installed map[string]string
		want      []string
	}{
		"missing": {map[string]string{"lint-a": "2.5.0"}, []string{"typescript", "6.0.3"}},
		"another": {map[string]string{"lint-a": "2.5.0", "typescript": "5.9.0"}, []string{"typescript", "6.0.3", "5.9.0"}},
	} {
		pw := resolvingWorld(t, c.installed)
		got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
		if err != nil || got.Word != model.NotReady {
			t.Errorf("%s: got %+v, %v, want not ready", name, got, err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(got.Missing["lint-a"], w) {
				t.Errorf("%s: the refusal %q does not name %q", name, got.Missing["lint-a"], w)
			}
		}
		if pw.steps.bound != 0 {
			t.Errorf("%s: %d step runners bound, want none", name, pw.steps.bound)
		}
	}
}

// TestProveReadsAPackageFileUpToItsBound: a package.json of the bound is read
// for its version, and one byte more refuses the package by name.
// boundary: maxPackageFile
func TestProveReadsAPackageFileUpToItsBound(t *testing.T) {
	t.Parallel()
	const head, tail = `{"version": "2.5.0", "pad": "`, `"}`
	for size, ok := range map[int]bool{coreapi.MaxPackageFile: true, coreapi.MaxPackageFile + 1: false} {
		pw := resolvingWorld(t, map[string]string{"typescript": "6.0.3"},
			map[string]string{"node_modules/lint-a/package.json": head + strings.Repeat("a", size-len(head)-len(tail)) + tail})
		got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
		if err != nil || ok != (got.Missing["lint-a"] == "") || !ok && !strings.Contains(got.Missing["lint-a"], "lint-a") {
			t.Errorf("%d bytes: %+v, %v", size, got, err)
		}
	}
}
