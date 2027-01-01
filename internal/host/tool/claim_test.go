package tool_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
)

// standinProgram is the program a claim's test builds where it needs one.
const standinProgram = "./internal/host/tool/testdata/standin/prog"

// noScripts is whether the system starts a program by a name with an ending of
// its own, as Windows does, which reads no #! line either: a script is no
// program there.
func noScripts() bool { return proc.LocalFileName("a") != "a" }

// TestAClaimsProgramIsNoneOfTheProjects: a claim's program is found outside
// the project, and neither a program the project holds nor a script whose
// interpreter it holds is found for it. Where a script is no program
// (noScripts) the two that are to be told apart are built ones, and none runs
// through an interpreter: the script put for lint-through is not found at all.
// Planted failure: a command the project holds would be shown for approval.
func TestAClaimsProgramIsNoneOfTheProjects(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	root, bin := filepath.Join(base, "project"), filepath.Join(base, "bin")
	put := func(at, text string) string {
		if err := os.MkdirAll(filepath.Dir(at), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
		return at
	}
	for _, dir := range []string{root, bin} {
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	// a built program: the system starts no script through a script.
	built := testenv.Build(standinProgram)
	script := "#!" + built.Install(t, bin, "interp") + "\n"
	outside := put(filepath.Join(bin, "lint-out"), script)
	put(filepath.Join(root, "bin", "lint-in"), script)
	if noScripts() {
		outside = built.Install(t, bin, "lint-out")
		built.Install(t, filepath.Join(root, "bin"), "lint-in")
		data, err := os.ReadFile(outside)
		if err != nil {
			t.Fatal(err)
		}
		script = string(data)
	}
	runs := built.Install(t, root, "interp")
	put(filepath.Join(bin, "lint-through"), "#!"+runs+"\n")
	tl := tool.New(tool.Config{Path: bin + string(filepath.ListSeparator) + filepath.Join(root, "bin"), Lang: "C"})
	project := model.Root(filepath.ToSlash(root))

	got, err := tl.ClaimProgram(t.Context(), project, "lint-out")
	if err != nil || got.Path != filepath.ToSlash(outside) {
		t.Errorf("the program outside is %q, %v", got.Path, err)
	}
	if sum, _, err := digest.Reader(strings.NewReader(script)); err != nil || got.Digest != sum {
		t.Errorf("the digest of the program file is %q, want %q (%v)", got.Digest, sum, err)
	}
	for _, name := range []string{"lint-in", "lint-through"} {
		if got, err := tl.ClaimProgram(t.Context(), project, name); err == nil {
			t.Errorf("%s of the project is found at %s", name, got.Path)
		}
	}
}

// TestAClaimsInterpreterIsFollowedThroughItsLinks: an interpreter a script
// names through a link is judged by the way to what runs, as a usual Linux's
// /bin/sh is: it is found when that way is trusted and outside the project.
// Where a script is no program (noScripts) no interpreter is named, so the
// trusted case can't exist: each of the scripts is refused there.
// Planted failures: the interpreter compared with no link followed (the trusted
// link is refused); the project not kept apart on the way (the link through it
// is found).
func TestAClaimsInterpreterIsFollowedThroughItsLinks(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	root, bin, open := filepath.Join(base, "project"), filepath.Join(base, "bin"), filepath.Join(base, "open")
	for _, dir := range []string{root, bin, open} {
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	built := testenv.Build(standinProgram)
	put := func(at string, data []byte) string {
		if err := os.WriteFile(at, data, 0o700); err != nil {
			t.Fatal(err)
		}
		return at
	}
	link := func(to, at string) string {
		testenv.Link(t, to, at)
		return at
	}
	outside := built.Install(t, bin, "interp")
	inside := built.Install(t, root, "interp")
	scripts := map[string]string{
		"trusted": filepath.Join(link(bin, filepath.Join(base, "usr-bin")), filepath.Base(link(outside, filepath.Join(bin, "sh")))),
		"open":    link(outside, filepath.Join(open, "sh")),
		"ends-in": link(inside, filepath.Join(bin, "sh-in")),
		"passes":  link(link(outside, filepath.Join(root, "out")), filepath.Join(bin, "sh-passes")),
	}
	for name, interpreter := range scripts {
		put(filepath.Join(bin, name), []byte("#!"+interpreter+"\n"))
	}
	if err := os.Chmod(open, 0o777); err != nil {
		t.Fatal(err)
	}
	tl := tool.New(tool.Config{Path: bin, Lang: "C"})
	project := model.Root(filepath.ToSlash(root))

	if _, err := tl.ClaimProgram(t.Context(), project, "trusted"); (err == nil) == noScripts() {
		t.Errorf("an interpreter through a trusted link outside, where a script is no program: %t: %v", noScripts(), err)
	}
	for _, name := range []string{"open", "ends-in", "passes"} {
		if got, err := tl.ClaimProgram(t.Context(), project, name); err == nil {
			t.Errorf("%s is found at %s", name, got.Path)
		}
	}
}
