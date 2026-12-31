package audit_test

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestOwnHooksAreTheTrackedFilesTheTableWires: a project's own hook is a file
// git tracks, at a place the table wires and under the hook's own name, or a
// lefthook file that holds the hook.
// Risk: a file of this machine alone taken for the project's, and a line that
// points git at it.
func TestOwnHooksAreTheTrackedFilesTheTableWires(t *testing.T) {
	t.Parallel()
	wired := map[string][]string{
		"pre-push":   {".husky/pre-push", "lefthook.yml"},
		"pre-commit": {"hooks/pre-commit", ".githooks/pre-commit", ".husky/pre-commit", ".git/hooks/pre-commit", ".pre-commit-config.yaml"},
	}
	tracked := audit.TrackedFiles{
		Known: true,
		Paths: []string{".githooks/pre-commit", ".husky/pre-commit", ".git/hooks/pre-commit", ".pre-commit-config.yaml", "lefthook.yml"},
		Links: []string{".husky/pre-commit"},
	}
	read := func(file string) ([]byte, error) {
		switch file {
		case ".githooks/pre-commit":
			return []byte("run\n"), nil
		case "hooks/pre-commit":
			return []byte("untracked\n"), nil
		}
		return nil, errors.New("read of " + file)
	}
	lefthook := func(hook string) (string, string) {
		if hook == "pre-push" {
			return "lefthook.yml", ""
		}
		return "", ""
	}
	own, unread := audit.OwnHooks(wired, tracked, read, lefthook)
	want := []audit.OwnHook{
		{Name: "pre-commit", Files: []audit.OwnHookFile{
			{File: ".githooks/pre-commit", Bytes: []byte("run\n")},
			{File: ".husky/pre-commit", Unread: "it is a symbolic link"},
		}},
		{Name: "pre-push", Lefthook: "lefthook.yml"},
	}
	if !reflect.DeepEqual(own, want) || len(unread) != 0 {
		t.Errorf("own = %+v, unread = %+v, want %+v and none", own, unread, want)
	}
}

// TestOwnHooksSayWhatTheyCouldNotRead: a tracked file that is gone is no hook,
// one that cannot be read is compared with nothing, and a lefthook file that
// cannot be read is named. Risk: silence read as a hook that runs.
func TestOwnHooksSayWhatTheyCouldNotRead(t *testing.T) {
	t.Parallel()
	wired := map[string][]string{"pre-commit": {"hooks/pre-commit", ".githooks/pre-commit"}}
	tracked := audit.TrackedFiles{Known: true, Paths: []string{"hooks/pre-commit", ".githooks/pre-commit"}}
	read := func(file string) ([]byte, error) {
		if file == "hooks/pre-commit" {
			return nil, fs.ErrNotExist
		}
		return nil, fs.ErrPermission
	}
	lefthook := func(string) (string, string) { return "", "lefthook.toml is not read" }
	own, unread := audit.OwnHooks(wired, tracked, read, lefthook)
	want := []audit.OwnHook{{Name: "pre-commit", Files: []audit.OwnHookFile{{File: ".githooks/pre-commit", Unread: "it cannot be read"}}}}
	wantUnread := []audit.HookUnjudged{{Hook: "pre-commit", Why: "lefthook.toml is not read"}}
	if !reflect.DeepEqual(own, want) || !reflect.DeepEqual(unread, wantUnread) {
		t.Errorf("own = %+v, unread = %+v, want %+v and %+v", own, unread, want, wantUnread)
	}
}
