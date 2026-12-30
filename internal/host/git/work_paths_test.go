package git_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// A file git ignores is not listed, one the index holds is though an ignore
// file names it, and a folder of the repository lists its own, by its paths.
func TestWorkPathsAreTrackedAndUntrackedAndNotIgnored(t *testing.T) {
	t.Parallel()
	home, root, _ := standsAt(t, nil)
	put := func(p, text string) {
		t.Helper()
		full := filepath.Join(string(root), filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("sub/.gitignore", "out.yml\nheld.yml\n")
	put("sub/held.yml", "x")
	story(t, home, string(root), "add", "-f", "sub/held.yml")
	put("sub/out.yml", "x")
	put("sub/new.yml", "x")

	g := adapter(t, configtest.Git(t), home)
	got, err := g.WorkPaths(t.Context(), model.Root(filepath.Join(string(root), "sub")))
	if want := []string{".gitignore", "held.yml", "new.yml"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("WorkPaths of a folder = %v, %v; want %v", got, err, want)
	}
}

// A folder git cannot open is a failure, never a list without its files.
func TestWorkPathsFailsOverAFolderItCannotOpen(t *testing.T) {
	t.Parallel()
	if !testenv.KeepsModes(t) {
		return
	}
	home, root, _ := standsAt(t, nil)
	shut := filepath.Join(string(root), "shut")
	if err := os.Mkdir(shut, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o700) })
	if got, err := adapter(t, configtest.Git(t), home).WorkPaths(t.Context(), root); err == nil {
		t.Errorf("WorkPaths = %v, want an error", got)
	}
}
