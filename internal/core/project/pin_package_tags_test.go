package project_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// tagged is monorepo with files over it, read with its packages' pins.
func tagged(t *testing.T, files map[string]string) (port.Tree, project.Loaded, error) {
	t.Helper()
	all := monorepo()
	var paths []string
	maps.Copy(all, files)
	for p := range all {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	w := porttest.NewWorld(t)
	w.Seed(repoDir, all)
	p := w.Ports()
	l, err := loadLocked(t, p.Tree, p.FileNames, port.Readers{Medium: p.Medium, Remote: p.Remote}, repoDir, pinName)
	if err != nil {
		t.Fatal(err)
	}
	nested, err := project.NestedOf(p.Tree, p.FileNames, l, paths).Packaged(p.Tree, p.FileNames, l)
	l.Packages = nested.Pins
	return p.Tree, l, err
}

// TestAPackagesTagsStandInPlaceOfAManifest. Risk: a package's tags are read
// and not held, so its folder is judged by the root's.
func TestAPackagesTagsStandInPlaceOfAManifest(t *testing.T) {
	t.Parallel()
	tree, l, err := tagged(t, map[string]string{
		"tools/.gragas/pin.json":        `{"format":1,"tags":["part:go"]}` + "\n",
		"tools/sub/a.go":                "package a\n",
		"site/.gragas/pin.json":         `{"format":1,"tags":["part:web","kind:service"]}` + "\n",
		"packages/api/.gragas/pin.json": `{"format":1,"level":[{"for":"all","is":"report"}]}` + "\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, file, parts, kinds string }{
		{"tools/sub/a.go", "tools/.gragas/pin.json", "go", "cli service"},
		{"site", "site/.gragas/pin.json", "web", "service"},
		// a pin with no tags leaves the folder's manifest to say them
		{"packages/api/internal/a.go", "packages/api/.gragas/manifest.json", "go", "cli service"},
	} {
		s, err := project.ScopeOf(tree, l, names(), c.path)
		if err != nil {
			t.Fatal(err)
		}
		if s.Manifest != c.file || strings.Join(s.Parts, " ") != c.parts || strings.Join(s.Kinds, " ") != c.kinds || len(s.Widened) > 0 {
			t.Errorf("%s: %q, parts %q, kinds %q, widened %v", c.path, s.Manifest, s.Parts, s.Kinds, s.Widened)
		}
	}
}

// TestAPackagesTagsNeverWidenTheRootsOrStandBesideAManifest. Risk: a package
// turns on what the project never took, or two files say one folder's kind.
func TestAPackagesTagsNeverWidenTheRootsOrStandBesideAManifest(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ folder, tags, says string }{
		"a part the root lacks": {"tools", `"part:go","part:python"`, "the tag part:python, which .gragas/pin.json does not"},
		"a kind the root lacks": {"tools", `"part:go","kind:library"`, "the tag kind:library, which .gragas/pin.json does not"},
		"another dimension":     {"tools", `"part:go","mark:no-database"`, "the rest is the project's, in .gragas/pin.json"},
		"no part":               {"tools", `"kind:cli"`, "tags names no part"},
		"beside a manifest":     {"packages/api", `"part:go"`, "packages/api/.gragas/pin.json: has tags and packages/api/.gragas/manifest.json is there"},
	} {
		file := c.folder + "/.gragas/pin.json"
		tree, l, err := tagged(t, map[string]string{file: `{"format":1,"tags":[` + c.tags + `]}` + "\n"})
		if err == nil {
			_, err = project.ScopeOf(tree, l, names(), c.folder)
		}
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
}
