package git

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/model"
)

// The folder git names is read for the files asked for alone: its place below the root is answered and no other, a
// name it does not hold is no file, and what is no regular file of a readable size is not read.
// Planted failures: a folder outside the root is named; a folder under a hook's name, or a huge file, is read; a folder
// that is a file is an error.
func TestAHooksFolderIsReadForTheNamesAsked(t *testing.T) {
	t.Parallel()
	root, outside := testenv.TempDir(t), testenv.TempDir(t)
	put := func(file, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(root, "own", "_", "pre-push"), "push\n")
	put(filepath.Join(outside, "pre-commit"), strings.Repeat("x", maxHook+1))
	put(filepath.Join(outside, "pre-push", "in"), "")
	put(filepath.Join(root, "plain"), "")
	names := []string{"pre-commit", "pre-push"}
	push := map[string]model.HookThere{"pre-push": {Bytes: []byte("push\n")}}
	for name, c := range map[string]struct {
		printed string
		want    model.HooksHere
	}{
		"from the root": {"own/_\n", model.HooksHere{Below: "own/_", Files: push}},
		"a whole path":  {filepath.ToSlash(filepath.Join(root, "own", "_")) + "\n", model.HooksHere{Below: "own/_", Files: push}},
		"outside": {filepath.ToSlash(outside) + "\n", model.HooksHere{Files: map[string]model.HookThere{
			"pre-commit": {Unread: "it is larger than a hook is read"}, "pre-push": {Unread: "it is not a regular file"},
		}}},
		"no folder": {"none\n", model.HooksHere{Below: "none", Files: map[string]model.HookThere{}}},
		"a file":    {"plain\n", model.HooksHere{Below: "plain", Files: map[string]model.HookThere{}}},
	} {
		if got := hooksIn(root, c.printed, names); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

// A hook of exactly the most bytes read is read whole, and one byte more is
// not.
// boundary: maxHook
func TestAHookIsReadUpToItsBound(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	for name, size := range map[string]int{"at": maxHook, "past": maxHook + 1} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Repeat("x", size)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, has := readHook(filepath.Join(dir, "at")); !has || len(got.Bytes) != maxHook || got.Unread != "" {
		t.Errorf("at the bound: %d bytes, %q, %v", len(got.Bytes), got.Unread, has)
	}
	if got, has := readHook(filepath.Join(dir, "past")); !has || got.Bytes != nil || got.Unread == "" {
		t.Errorf("past the bound: %d bytes, %q, %v", len(got.Bytes), got.Unread, has)
	}
}
