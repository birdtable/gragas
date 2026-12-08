package layers_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/layers"
)

// testsOnlyTable is small with the library's row marked tests: only, an also
// that names no files, and one that names a product file.
func testsOnlyTable(row string) string {
	return strings.Replace(small, alsoLib, row, 1)
}

// TestATestsOnlyLibraryIsSparedInTestFilesAlone: the owner and an also that
// names no files are spared in their test files, so a product file of either
// that imports the library is refused; an also that names a product file keeps
// it. A row without the key is spared whole folders, as before.
func TestATestsOnlyLibraryIsSparedInTestFilesAlone(t *testing.T) {
	t.Parallel()
	current := "        " + layers.BeginMark + "\n        " + layers.EndMark + "\n"
	row := `{path: example.org/lib, owner: internal/host/x, tests: only, also: [{owner: internal/core/b, why: "A1: its tests"}, {owner: internal/port/testing, why: "A1: one file and its tests", files: [one.go, tests]}]}`
	lint, err := parse(t, testsOnlyTable(row)).Lint([]byte(current))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"!**/internal/host/x/*_test.go"`, `"!**/internal/core/b/*_test.go"`, `"!**/internal/port/testing/one.go"`, `"!**/internal/port/testing/*_test.go"`} {
		if !strings.Contains(string(lint), want) {
			t.Errorf("the lint rule lacks %s", want)
		}
	}
	for _, not := range []string{`"!**/internal/host/x/*.go"`, `"!**/internal/core/b/*.go"`, `"!**/internal/port/testing/*.go"`} {
		if strings.Contains(string(lint), not) {
			t.Errorf("the lint rule still spares a whole folder: %s", not)
		}
	}
	// The control: the same row with no key is spared whole folders.
	plain := `{path: example.org/lib, owner: internal/host/x, also: [{owner: internal/core/b, why: "A1: its tests"}]}`
	lint, err = parse(t, testsOnlyTable(plain)).Lint([]byte(current))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"!**/internal/host/x/*.go"`, `"!**/internal/core/b/*.go"`} {
		if !strings.Contains(string(lint), want) {
			t.Errorf("the row without the key lacks %s", want)
		}
	}
	if wide := parse(t, testsOnlyTable(row)).WideAlsos(); len(wide) != 0 {
		t.Errorf("WideAlsos = %q, want none: a tests only row's alsos cover test files", wide)
	}
}

// TestTestsOutOfFormIsRefused: the key is only, and a row it marks has an owner.
func TestTestsOutOfFormIsRefused(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ row, want string }{
		"another word": {`{path: example.org/lib, owner: internal/host/x, tests: all}`, "tests is only"},
		"a flag":       {`{path: example.org/lib, owner: internal/host/x, tests: true}`, "tests is only"},
		"no owner":     {`{path: example.org/lib, why: "A1: none", tests: only}`, "tests: only needs an owner"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := layers.Parse([]byte(testsOnlyTable(c.row)))
			if !errors.Is(err, layers.ErrTable) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("Parse = %v, want ErrTable saying %q", err, c.want)
			}
		})
	}
}
