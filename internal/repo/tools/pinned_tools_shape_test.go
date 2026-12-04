package tools

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The task tools half of gragas#1088 (its parts A, B and C) is held in Go since the node check and
// the go tools' loop left the Taskfile (gragas#1655): cmd/gragas-dev's
// TestToolsCheckHoldsNodeToNodeVersionWhateverTheLineEnds and
// TestToolsGoHoldsAWindowsToolByItsExeNameWithoutAnExecuteBit.

// bareToolLookups are the lines of a test file that open the repository's own pinned tool by a bare name, which
// task tools places as <tool>.exe on Windows (gragas#1370): a join of the root below .tools/bin ending in a
// literal name, and a ./.tools/bin/ path. The helper pinnedPath is the one place the name gets its suffix; a
// scratch folder's own fake (a join of dir, not of the root) is no lookup of the real tool.
func bareToolLookups(text string) []string {
	bare := regexp.MustCompile(`(?:abs|root)\b[^\n]*"\.tools", "bin", "[A-Za-z-]+"\)|"\./\.tools/bin/`)
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		if bare.MatchString(line) {
			out = append(out, strings.TrimSpace(line))
		}
	}
	return out
}

// TestNoTestOpensAPinnedToolByItsBareName holds (gragas#1370) that the tests of internal and internal/repo look a pinned tool
// up through pinnedPath. Planted: a join of the root ending in "node", and a ./.tools/bin/task path, are
// named; the helper's call and a scratch folder's fake are not.
func TestNoTestOpensAPinnedToolByItsBareName(t *testing.T) {
	t.Parallel()
	for _, plant := range []string{
		`os.Stat(filepath.Join(abs, ".tools", "bin", "node"))`,
		`os.Stat(filepath.Join(root, ".tools", "bin", "gotestsum"))`,
		`exec.CommandContext(t.Context(), "./.tools/bin/task")`,
	} {
		if len(bareToolLookups(plant)) != 1 {
			t.Errorf("the bare lookup %q is not named", plant)
		}
	}
	for _, fine := range []string{
		`os.Stat(pinnedPath(t, "node"))`,
		`bin := filepath.Join(dir, ".tools", "bin", "task")`,
		`return filepath.Join(abs, ".tools", "bin", name+goEXE(t))`,
	} {
		if got := bareToolLookups(fine); len(got) != 0 {
			t.Errorf("%q is named: %v", fine, got)
		}
	}
	// internal's tests are split by subject into internal/repo/<group>, and the helpers they share
	// are internal/repo/repotest's (gragas#2648): each is read, from the root.
	var files []string
	for _, pattern := range []string{"internal/*_test.go", "internal/repo/*/*_test.go", "internal/repo/repotest/*.go"} {
		matched, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern)))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range matched {
			rel, err := filepath.Rel(root, m)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, filepath.ToSlash(rel))
		}
	}
	if !slices.Contains(files, "internal/repo/tools/pinned_tools_shape_test.go") || !slices.Contains(files, "internal/repotest_test.go") {
		t.Fatalf("the scan does not reach the split tests: %v", files)
	}
	for _, f := range files {
		if f == "internal/repo/tools/pinned_tools_shape_test.go" {
			continue
		}
		for _, line := range bareToolLookups(read(t, f)) {
			t.Errorf("%s opens a pinned tool by its bare name, which Windows has as <tool>.exe (use pinnedPath): %s", f, line)
		}
	}
}
