package tool_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
)

// TestAClaimsProgramIsNoneOfTheProjects: a claim's program is found outside
// the project, and neither a program the project holds nor a script whose
// interpreter it holds is found for it.
// Planted failure: a command the project holds would be shown for approval.
func TestAClaimsProgramIsNoneOfTheProjects(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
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
	// a binary: the system starts no script through a script.
	binary, err := os.ReadFile("/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	outside := put(filepath.Join(bin, "lint-out"), "#!/bin/sh\n")
	put(filepath.Join(root, "bin", "lint-in"), "#!/bin/sh\n")
	runs := put(filepath.Join(root, "interp"), string(binary))
	put(filepath.Join(bin, "lint-through"), "#!"+runs+"\n")
	tl := tool.New(tool.Config{Path: bin + string(filepath.ListSeparator) + filepath.Join(root, "bin"), Lang: "C"})
	project := model.Root(filepath.ToSlash(root))

	got, err := tl.ClaimProgram(t.Context(), project, "lint-out")
	if err != nil || got.Path != filepath.ToSlash(outside) {
		t.Errorf("the program outside is %q, %v", got.Path, err)
	}
	if sum, _, err := digest.Reader(strings.NewReader("#!/bin/sh\n")); err != nil || got.Digest != sum {
		t.Errorf("the digest of the program file is %q, want %q (%v)", got.Digest, sum, err)
	}
	for _, name := range []string{"lint-in", "lint-through"} {
		if got, err := tl.ClaimProgram(t.Context(), project, name); err == nil {
			t.Errorf("%s of the project is found at %s", name, got.Path)
		}
	}
}
