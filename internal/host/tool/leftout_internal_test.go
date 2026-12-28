package tool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/trust/trusttest"
	"github.com/birdtable/go-proc/proc"

	"github.com/birdtable/gragas/internal/model"
)

// A program that only a folder pinnedPath left out holds is refused naming
// that folder and why; a name in no folder is said to be in none. Planted:
// leftOut answering nil (the first two rows red).
func TestAProgramInALeftOutFolderIsSaidToBeThere(t *testing.T) {
	t.Parallel()
	root, outside := filestest.Private(t), filestest.Private(t)
	open, held := filepath.Join(outside, "open"), filepath.Join(root, "bin")
	for _, dir := range []string{open, held} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, proc.LocalFileName("node")), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	trusttest.Loosen(t, open, trusttest.OthersWrite)
	for _, c := range []struct {
		name, path string
		want       []string
	}{
		{"others can write", open, []string{open, "is left out", "or put node in a folder only this account and root can write, first on the PATH"}},
		{"in the project", held, []string{held, "lies in the project"}},
		{"nowhere", outside, []string{"is in no folder of the PATH"}},
	} {
		tl := &Tool{cfg: Config{Path: c.path}}
		in := tl.within(model.Root(filepath.ToSlash(root)), true)
		_, err := tl.program("node", "the script", in)
		if err == nil {
			t.Fatalf("%s: no refusal", c.name)
		}
		said := err.Error()
		if r, ok := err.(*Refused); ok { //nolint:errorlint // the refusal itself
			said += "\n" + r.Hint()
		}
		for _, want := range c.want {
			if !strings.Contains(said, want) {
				t.Errorf("%s: %q lacks %q", c.name, said, want)
			}
		}
	}
}
