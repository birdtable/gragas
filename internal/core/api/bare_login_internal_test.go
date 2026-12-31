package coreapi

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALoginWithNoSchemeIsTold: a user and a password before a host are told
// with no scheme before them, and an alias at a version, an image at a digest,
// a path at a Windows drive, a git address and a plugin's ref are none.
//
// Risk: a login is said, or a refusal loses the name that mends it.
func TestALoginWithNoSchemeIsTold(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]bool{
		"someone:zq12pw@host.example":               true,
		"someone:zq12pw@host.example/dir":           true,
		"someone:zq12pw@host.example:8080":          true,
		"someone:zq12pw@10.0.0.1":                   true,
		"someone:zq12pw@host.example,":              true,
		"someone:zq12pw@host.example:":              true,
		`"someone:zq12pw@host.example"`:             true,
		"dir/someone:zq12pw@host.example":           true,
		"someone:zq@1.2.3@host.example":             true,
		"(someone:zq12pw@host.example)":             true,
		"--flag=someone:zq12pw@host.example":        true,
		"`someone:zq12pw@host.example`:":            true,
		"someone:zq\"12pw@host.example":             true,
		"npm:alias@1.2.3":                           false,
		"npm:@scope/name@1.2.3":                     false,
		"settings.json:12:standin@1.4.2:":           false,
		"standin@1.0.0":                             false,
		"git@host.example:path":                     false,
		LoginWord(t, "drive-folder"):                false,
		LoginWord(t, "drive-folder-slashes"):        false,
		"node:20@sha256:" + strings.Repeat("a", 64): false,
		"someone@host.example":                      false,
		"a.go:12:3":                                 false,
	} {
		if got := bareLogin(word); got != want {
			t.Errorf("%q holds a login = %v, want %v", word, got, want)
		}
	}
}

// answering is a tree whose reads end as told, whatever the path is.
type answering struct {
	port.Tree
	data []byte
	err  error
}

func (a answering) ReadWithin(model.Root, string, int64, port.Names) ([]byte, error) {
	return a.data, a.err
}

// TestTheCopysRefusalSaysNoLogin: a path of the lock that holds a login is
// hidden where the copy's file has another digest and where it cannot be read,
// and there the cause's own words are left out and still matched. Another path
// is said, with the cause.
func TestTheCopysRefusalSaysNoLogin(t *testing.T) {
	t.Parallel()
	tree := porttest.NewWorld(t).Ports().Tree
	for _, at := range []string{"someone:zq12pw@host.example", "https:/someone:zq12pw@host.example/r", "https:/someone@host.example/r", "dir/file.json"} {
		shown := at == "dir/file.json"
		unread := &fs.PathError{Op: "open", Path: at, Err: fs.ErrNotExist}
		lock := &model.LockRecord{Rulebooks: []model.LockRulebook{{Files: []model.LockFile{{Path: at, Digest: "sha256:0"}}}}}
		for name, read := range map[string]answering{"another digest": {tree, []byte("x"), nil}, "not read": {tree, nil, unread}} {
			err := heldToLock(read, lock)("/copy", model.TreeSum{})
			if err == nil || strings.Contains(err.Error(), "zq12pw") || strings.Contains(err.Error(), at) != shown {
				t.Errorf("%s, %s: %v, want a refusal, its path said: %v", at, name, err, shown)
			}
			if name == "not read" && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s, %s: %v does not match its cause", at, name, err)
			}
		}
	}
}

// TestAnInstalledFilesFindingSaysNoLogin: a file of an installed build, held to
// the lock or to the release an upgrade moves to, whose path or whose path in
// its folder holds a login. The key and the message hide the path, whichever
// way the file differs, and each file keeps a finding of its own, with its
// digest. The place stays as it is in the run's own result, and MaskedProject
// hides it with no names list. An upgrade joins the messages alone.
func TestAnInstalledFilesFindingSaysNoLogin(t *testing.T) {
	t.Parallel()
	tree := porttest.NewWorld(t).Ports().Tree
	const one, two = "someone:zq12pw@host.example", "x/someone:zq12pw@host.example/r"
	files := []model.LockFile{{Path: one, Digest: "sha256:1"}, {Path: two, Digest: "sha256:2"}, {Path: "a.json", Digest: "sha256:3"}}
	for name, read := range map[string]answering{
		"another digest": {tree, []byte("x"), nil}, "gone": {tree, nil, fs.ErrNotExist}, "outside": {tree, nil, port.ErrOutside},
		"over the bound": {tree, nil, pluginbundle.ErrOverBound}, "not read": {tree, nil, fs.ErrPermission},
	} {
		for _, by := range []string{theLock, "release 1.1.0"} {
			got := heldInstalled(read, "/p", "node_modules/demo", files, by)
			if len(got) != len(files) {
				t.Fatalf("%s, %s: %d findings, want %d", name, by, len(got), len(files))
			}
			for i, f := range got {
				plain := i == 2
				if at := "node_modules/demo/" + files[i].Path; f.File != at || strings.Contains(f.Msg, at) != plain {
					t.Errorf("%s, %s: place %q and message %q for %s", name, by, f.File, f.Msg, at)
				}
				if strings.Contains(f.Entity+f.Msg, "zq12pw") || strings.Contains(f.Entity, files[i].Path) != plain {
					t.Errorf("%s, %s: key %q, message %q", name, by, f.Entity, f.Msg)
				}
				if name == "another digest" && !strings.Contains(f.Msg, by+" holds "+files[i].Digest) {
					t.Errorf("%s: %q does not say who holds which digest", by, f.Msg)
				}
			}
			said := MaskedProject(model.ProjectCheck{Findings: got}).Findings
			if said[0].File != loginNotShown || said[1].File != loginNotShown || said[2].File != got[2].File || got[0].File == loginNotShown {
				t.Errorf("%s, %s: places said %q, %q, %q", name, by, said[0].File, said[1].File, said[2].File)
			}
		}
	}
	// a user alone is told by the folder before it
	if f := heldInstalled(answering{tree, nil, fs.ErrNotExist}, "/p", "https:", []model.LockFile{{Path: "someone@host.example/r"}}, theLock); strings.Contains(f[0].Entity+f[0].Msg, "someone") {
		t.Errorf("a login told by its folder is said: %q, %q", f[0].Entity, f[0].Msg)
	}
}
