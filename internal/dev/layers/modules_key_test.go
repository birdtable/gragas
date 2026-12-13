package layers_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/layers"
)

// TestAModulesFolderIsSparedTheBanOfItsLibraryAndNoOtherIsRefusedLess: a row
// with modules: [store] spares the files of that folder, its own and those below
// it, the library's ban, and the row's other folders are spared nothing more;
// the same row without the key spares no such folder, so a file there is
// refused (the module that holds a library cannot refuse itself, and no other
// file may import it).
func TestAModulesFolderIsSparedTheBanOfItsLibraryAndNoOtherIsRefusedLess(t *testing.T) {
	t.Parallel()
	current := "        " + layers.BeginMark + "\n        " + layers.EndMark + "\n"
	row := `{path: example.org/lib, modules: [store], why: "the module of its own holds it"}`
	lint, err := parse(t, strings.Replace(small, alsoLib, row, 1)).Lint([]byte(current))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"!${base-path}/store/*.go"`, `"!${base-path}/store/**/*.go"`} {
		if !strings.Contains(string(lint), want) {
			t.Errorf("the lint rule lacks %s", want)
		}
	}
	bare := `{path: example.org/lib, why: "no module holds it"}`
	lint, err = parse(t, strings.Replace(small, alsoLib, bare, 1)).Lint([]byte(current))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(lint), "store") {
		t.Errorf("a row with no modules key spares a folder:\n%s", lint)
	}
}
