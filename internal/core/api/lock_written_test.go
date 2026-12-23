package coreapi_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// withWritten is the lock data with one file written through a plugin.
func withWritten(t *testing.T, data string) string {
	t.Helper()
	l := lockOf(t, data)
	sum := digest.Prefixed([]byte("x"))
	l.Plugins = append(l.Plugins, model.LockPlugin{Name: "zz-helper", Version: "1.0.0", Digest: sum})
	l.Written = []model.WrittenFile{{Path: "AGENTS.md", Digest: model.Digest(sum), Plugin: "zz-helper"}}
	out, err := project.WriteLockRecord(l)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func lockOf(t *testing.T, data string) model.LockRecord {
	t.Helper()
	l, err := project.ReadLockRecord(project.LockPath, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// carried fails unless the lock after was rewritten and lists what before did.
func carried(t *testing.T, before, after string) {
	t.Helper()
	if after == before {
		t.Fatalf("the lock was not rewritten, so the list was not put to the test:\n%s", after)
	}
	was, is := lockOf(t, before), lockOf(t, after)
	if !slices.Equal(is.Written, was.Written) || is.Format != 2 {
		t.Errorf("the lock lists %v in format %d, want %v in format 2", is.Written, is.Format, was.Written)
	}
}

func TestInitAgainKeepsTheFilesWrittenThroughAPlugin(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	held, _ := w.File(root, ".gragas/lock.json")
	before := withWritten(t, held)
	if err := w.Ports().Writer.Replace(root, ".gragas/lock.json", []byte(before)); err != nil {
		t.Fatal(err)
	}
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	second, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}, "run-2", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	if out := second.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("init = %+v", out)
	}
	if after, _ := w.File(root, ".gragas/lock.json"); after != before {
		t.Errorf("the lock was changed to\n%s", after)
	}
}

func TestPresetKeepsTheFilesWrittenThroughAPlugin(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
	before := withWritten(t, presetHolds(t, u, ""))
	u.files = map[string]string{upLock: before}
	w, root, _, change := presetIn(t, u)
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("preset = %+v", out)
	}
	after, _ := w.File(root, upLock)
	carried(t, before, after)
}

// TestOnlyTheAgentFilesCodeMakesAWrittenFile: the list of the files written
// has one writer, so a new one is seen here. Risk: a file listed as gragas's
// own, which a later run removes, that gragas never wrote.
func TestOnlyTheAgentFilesCodeMakesAWrittenFile(t *testing.T) {
	t.Parallel()
	own := []string{"core/project/agent_plan.go"}
	var made []string
	err := filepath.WalkDir("../..", func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(at, ".go") || strings.HasSuffix(at, "_test.go") {
			return err
		}
		data, err := os.ReadFile(at)
		if err == nil && strings.Contains(string(data), "WrittenFile{") {
			made = append(made, strings.TrimPrefix(filepath.ToSlash(at), "../../"))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(made, own) {
		t.Errorf("entries of the files written are made in %v, want %v alone", made, own)
	}
}

// TestUpgradeKeepsTheFilesWrittenInTheLockItMoves: the lock an upgrade moves
// lists what it did before where no harness's refresh sets the list. Risk: a
// file no later run can tell is gragas's.
func TestUpgradeKeepsTheFilesWrittenInTheLockItMoves(t *testing.T) {
	t.Parallel()
	sum := model.Digest(digest.Prefixed([]byte("x")))
	lock := model.LockRecord{Written: []model.WrittenFile{{Path: "AGENTS.md", Digest: sum, Plugin: "zz-helper"}}}
	if got := coreapi.NextLock(lock).Written; !slices.Equal(got, lock.Written) {
		t.Errorf("the moved lock lists %v, want %v", got, lock.Written)
	}
}
