package tool_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// climbing is dir written from the top of its volume by way of two steps
// above that top.
func climbing(t *testing.T, dir string) string {
	t.Helper()
	top := dir
	for filepath.Dir(top) != top {
		top = filepath.Dir(top)
	}
	rest, err := filepath.Rel(top, dir)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(top) + "../../" + filepath.ToSlash(rest)
}

// TestAHeldStepIsGivenAFolderWithDotsByItsCleanName: a folder written with
// ".." reaches the held child as the folder it names, and a name that only
// begins with two dots is a name like any other. A linked folder reaches
// holding already resolved, by stillLinked at the step, and holding cleans it
// again: the rows hold the outcome, and neither one of the two alone.
func TestAHeldStepIsGivenAFolderWithDotsByItsCleanName(t *testing.T) {
	t.Parallel()
	mid, end, high, dots := private(t), private(t), private(t), private(t)
	rows := map[string]struct{ given, want string }{
		"in the middle":            {filepath.ToSlash(mid) + "/gone/../kept", filepath.Join(mid, "kept")},
		"at the end":               {filepath.ToSlash(end) + "/gone/..", filepath.Clean(end)},
		"above the root":           {climbing(t, high), filepath.Clean(high)},
		"a name of two dots first": {filepath.ToSlash(dots) + "/..name", filepath.Join(dots, "..name")},
	}
	// the folder a path goes through is there, so the path resolves as written
	for _, dir := range []string{mid, end} {
		if err := os.Mkdir(filepath.Join(dir, "gone"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	_, tl, s, _ := heldStep(t, private(t))
	for _, row := range rows {
		if err := os.MkdirAll(row.want, 0o700); err != nil {
			t.Fatal(err)
		}
		s.Scratch.LinkedAbove = append(s.Scratch.LinkedAbove, row.given)
	}
	if _, err := stepRunOf(t, bind(t, tl, s)); err != nil {
		t.Fatalf("an armed held run = %v", err)
	}
	b, err := os.ReadFile(filepath.Join(filepath.FromSlash(s.Scratch.Dir), fakeHeld))
	if err != nil {
		t.Fatal(err)
	}
	var h exit.Held
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	for name, row := range rows {
		if !slices.Contains(h.ReadOnly, row.want) {
			t.Errorf("%s: read-only = %q, want %q among them", name, h.ReadOnly, row.want)
		}
	}
	for _, d := range h.ReadOnly {
		if slices.Contains(strings.Split(filepath.ToSlash(d), "/"), "..") {
			t.Errorf("read-only holds %q, which is not clean", d)
		}
	}
}
