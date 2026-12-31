package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	testenv "github.com/birdtable/go-testkit"
)

// pseudoMod is a go.mod of module m with the lines of a require block.
func pseudoMod(m string, require ...string) string {
	return "module " + m + "\n\ngo 1.27.4\n\nrequire (\n\t" + strings.Join(require, "\n\t") + "\n)\n"
}

// The tags each plant starts from: every require of both files a tag, one of
// them an indirect pseudo-version, which the rule leaves out.
const (
	pseudoRootTag  = "example.com/a v1.4.0"
	pseudoToolsTag = "example.com/t v0.9.1"
	pseudoIndirect = "example.com/i v0.0.0-20240722160745-212f7b056ed0 // indirect"
)

// TestAPseudoVersionOnADirectRequireIsRefused holds supply.health.2 at the
// commit: a pseudo-version on a direct require of either file is red, in each
// of its three forms, as is a prerelease tag and a replace to either; a
// release tag, and a pseudo-version or prerelease reached only indirectly,
// are green; a
// file the check expects that is missing or does not parse is red, never
// green.
func TestAPseudoVersionOnADirectRequireIsRefused(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		root, tools string // "" is a file that is not there
		want        []string
	}{
		{"tags in both files", pseudoMod("r", pseudoRootTag), pseudoMod("t", pseudoToolsTag), nil},
		{"an indirect pseudo-version in each", pseudoMod("r", pseudoRootTag, pseudoIndirect), pseudoMod("t", pseudoToolsTag, pseudoIndirect), nil},
		{
			"a pseudo-version in the root module",
			pseudoMod("r", pseudoRootTag, "example.com/p v0.0.0-20250305212735-054e65f0b394"), pseudoMod("t", pseudoToolsTag),
			[]string{"go.mod:7: example.com/p requires v0.0.0-20250305212735-054e65f0b394, a pseudo-version"},
		},
		{
			"a pseudo-version in the tools module",
			pseudoMod("r", pseudoRootTag), pseudoMod("t", pseudoToolsTag, "example.com/p v1.1.2-0.20180830191138-d8f796af33cc"),
			[]string{"tools/go.mod:7: example.com/p requires v1.1.2-0.20180830191138-d8f796af33cc, a pseudo-version"},
		},
		{
			"a pseudo-version after a prerelease",
			pseudoMod("r", "example.com/p v1.3.0-rc.1.0.20240620070341-3dff1577cd52"), pseudoMod("t", pseudoToolsTag),
			[]string{"go.mod:6: example.com/p requires v1.3.0-rc.1.0.20240620070341-3dff1577cd52, a pseudo-version"},
		},
		{
			"a require outside a block",
			"module r\n\ngo 1.27.4\n\nrequire example.com/p v0.0.0-20250305212735-054e65f0b394\n", pseudoMod("t", pseudoToolsTag),
			[]string{"go.mod:5: example.com/p requires v0.0.0-20250305212735-054e65f0b394"},
		},
		{
			"a replace to a pseudo-version of an indirect module",
			pseudoMod("r", pseudoRootTag, pseudoIndirect) + "\nreplace example.com/i => example.com/fork v0.0.0-20250305212735-054e65f0b394\n", pseudoMod("t", pseudoToolsTag),
			[]string{"go.mod:10: example.com/i is replaced by example.com/fork v0.0.0-20250305212735-054e65f0b394, a pseudo-version"},
		},
		{"a replace to a tag", pseudoMod("r", pseudoRootTag) + "\nreplace example.com/a => example.com/fork v1.4.1\n", pseudoMod("t", pseudoToolsTag), nil},
		{
			"a prerelease in the root module",
			pseudoMod("r", pseudoRootTag, "example.com/p v1.3.0-rc.1"), pseudoMod("t", pseudoToolsTag),
			[]string{"go.mod:7: example.com/p requires v1.3.0-rc.1, a prerelease"},
		},
		{
			"a prerelease in the tools module",
			pseudoMod("r", pseudoRootTag), pseudoMod("t", pseudoToolsTag, "example.com/p v0.4.0-beta.2"),
			[]string{"tools/go.mod:7: example.com/p requires v0.4.0-beta.2, a prerelease"},
		},
		{
			"a replace to a prerelease",
			pseudoMod("r", pseudoRootTag) + "\nreplace example.com/a => example.com/fork v1.4.1-rc.1\n", pseudoMod("t", pseudoToolsTag),
			[]string{"go.mod:9: example.com/a is replaced by example.com/fork v1.4.1-rc.1, a prerelease"},
		},
		{"an indirect prerelease", pseudoMod("r", pseudoRootTag, "example.com/i v0.4.0-beta.2 // indirect"), pseudoMod("t", pseudoToolsTag), nil},
		{"a release tag marked +incompatible", pseudoMod("r", pseudoRootTag, "example.com/q v2.0.0+incompatible"), pseudoMod("t", pseudoToolsTag), nil},
		{"a replace by a local directory", pseudoMod("r", pseudoRootTag) + "\nreplace example.com/a => ../a\n", pseudoMod("t", pseudoToolsTag), nil},
		{"no root go.mod", "", pseudoMod("t", pseudoToolsTag), []string{"go.mod: missing, so nothing it requires is held"}},
		{"no tools go.mod", pseudoMod("r", pseudoRootTag), "", []string{"tools/go.mod: missing, so nothing it requires is held"}},
		{"neither file", "", "", []string{"go.mod: missing", "tools/go.mod: missing"}},
		{"a go.mod that does not parse", pseudoMod("r", "example.com/p main"), pseudoMod("t", pseudoToolsTag), []string{"go.mod: does not parse, so nothing it requires is held"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fsys := fstest.MapFS{}
			if c.root != "" {
				fsys["go.mod"] = &fstest.MapFile{Data: []byte(c.root)}
			}
			if c.tools != "" {
				fsys["tools/go.mod"] = &fstest.MapFile{Data: []byte(c.tools)}
			}
			otherToolModules(fsys)
			got, _ := pseudoFindings(fsys)
			if len(got) != len(c.want) {
				t.Fatalf("findings %q, want %d like %q", got, len(c.want), c.want)
			}
			for i, w := range c.want {
				if !strings.HasPrefix(got[i], w) {
					t.Errorf("finding %d is %q, want it to start %q", i, got[i], w)
				}
			}
		})
	}
}

// TestTheIndirectMarkIsReadAsGoReadsIt: the hold leaves out a require only by
// the // indirect comment go itself reads, so a comment that only looks like
// one, after another word or in another case, leaves the line held.
func TestTheIndirectMarkIsReadAsGoReadsIt(t *testing.T) {
	t.Parallel()
	for _, mark := range []string{"// not indirect", "// Indirect", "// indirectly"} {
		fsys := fstest.MapFS{
			"go.mod":       {Data: []byte(pseudoMod("r", "example.com/p v0.0.0-20250305212735-054e65f0b394 "+mark))},
			"tools/go.mod": {Data: []byte(pseudoMod("t", pseudoToolsTag))},
		}
		otherToolModules(fsys)
		if got, _ := pseudoFindings(fsys); len(got) != 1 {
			t.Errorf("a pseudo-version marked %q gave findings %q, want it held", mark, got)
		}
	}
}

// otherToolModules gives fsys an empty module for each listed tool module past
// tools/go.mod, so a case speaks of its own two files alone.
func otherToolModules(fsys fstest.MapFS) {
	for _, name := range pseudoModules() {
		if _, ok := fsys[name]; !ok && name != "go.mod" && name != "tools/go.mod" {
			fsys[name] = &fstest.MapFile{Data: []byte("module tools\n")}
		}
	}
}

// TestAToolsModuleHoldsTheModuleOfEachToolLine: go marks the require of a
// tool's module // indirect, and in tools it is held all the same; a tool line
// with no require is red, and so is a module file in tools the check does not
// list.
func TestAToolsModuleHoldsTheModuleOfEachToolLine(t *testing.T) {
	t.Parallel()
	const tool = "module tools\n\ntool example.com/p/v3/cmd/p\n"
	pseudo := tool + "\nrequire example.com/p/v3 v3.0.0-20250305212735-054e65f0b394 // indirect\n"
	for _, c := range []struct{ name, file, text, want string }{
		{"a pseudo-version of the tool", "tools/dupl/go.mod", pseudo, "tools/dupl/go.mod:5: example.com/p/v3 requires"},
		{"a tool no require holds", "tools/dupl/go.mod", tool, "tools/dupl/go.mod: no require names the module of the tool example.com/p/v3/cmd/p"},
		{"an unlisted module file", "tools/new.mod", "module tools\n", "tools/new.mod: a module file the check does not list"},
		{"an unlisted module folder", "tools/new/go.mod", "module tools\n", "tools/new/go.mod: a module file the check does not list"},
	} {
		fsys := fstest.MapFS{"go.mod": {Data: []byte("module r\n")}, "tools/go.mod": {Data: []byte("module t\n")}}
		otherToolModules(fsys)
		fsys[c.file] = &fstest.MapFile{Data: []byte(c.text)}
		if got, _ := pseudoFindings(fsys); len(got) != 1 || !strings.HasPrefix(got[0], c.want) {
			t.Errorf("%s: findings %q, want one that starts %q", c.name, got, c.want)
		}
	}
}

// TestTheTreesModulesRequireNoPseudoVersionDirectly holds the tree itself, so
// a builder's pull request, whose CI runs no commit tier, still proves it.
func TestTheTreesModulesRequireNoPseudoVersionDirectly(t *testing.T) {
	t.Parallel()
	got, held := pseudoFindings(os.DirFS(filepath.Join("..", "..")))
	if len(got) != 0 {
		t.Errorf("the tree's modules: %q", got)
	}
	if held == 0 {
		t.Error("the tree's modules held no require: the check read nothing")
	}
}

// TestPseudoVersionsReadsTheRepositoryAlone: the command reads through one
// os.Root, so a go.mod that is a link out of the repository leads nowhere: it
// is a finding, and the file it points at, a clean go.mod, is never held in
// its place.
func TestPseudoVersionsReadsTheRepositoryAlone(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(pseudoMod("r", pseudoRootTag)), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := outsideWith(t, "go.mod", pseudoMod("t", pseudoToolsTag))
	link(t, filepath.Join(outside, "go.mod"), filepath.Join(dir, "tools", "go.mod"))
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"pseudo-versions", "-C", dir}, &stdout, &stderr); code != exitFailed {
		t.Fatalf("exit %d, want %d; stdout %q, stderr %q", code, exitFailed, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "tools/go.mod: cannot be read") {
		t.Errorf("stdout %q does not refuse the linked tools/go.mod", stdout.String())
	}
}

// TestPseudoVersionsEndsOnItsCount: a clean repository ends done, on the
// count of the lines it held, and an argument it does not take is usage.
func TestPseudoVersionsEndsOnItsCount(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	files := fstest.MapFS{"go.mod": {Data: []byte(pseudoMod("r", pseudoRootTag, pseudoIndirect))}, "tools/go.mod": {Data: []byte(pseudoMod("t", pseudoToolsTag))}}
	otherToolModules(files)
	for name, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, f.Data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"pseudo-versions", "-C", dir}, &stdout, &stderr); code != exitDone {
		t.Fatalf("exit %d, want %d; stdout %q, stderr %q", code, exitDone, stdout.String(), stderr.String())
	}
	if want := "no module requires a pseudo-version or a prerelease directly\ncount: 2 requires\n"; stdout.String() != want {
		t.Errorf("stdout %q, want %q", stdout.String(), want)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run(t.Context(), []string{"pseudo-versions", "-C", dir, "extra"}, &stdout, &stderr); code != exitUsage {
		t.Errorf("an extra argument: exit %d, want %d", code, exitUsage)
	}
}
