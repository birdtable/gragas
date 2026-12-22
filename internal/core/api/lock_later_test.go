package coreapi_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// formTwo is the lock data with one file written through a plugin.
func formTwo(t *testing.T, data string) string {
	t.Helper()
	l, err := project.ReadLockRecord(project.LockPath, []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	sum := digest.Prefixed([]byte("x"))
	l.Plugins = append(l.Plugins, model.LockPlugin{Name: "zz-helper", Version: "1.0.0", Digest: sum})
	l.Written = []model.WrittenFile{{Path: "AGENTS.md", Digest: model.Digest(sum), Plugin: "zz-helper"}}
	out, err := project.WriteLockRecord(l)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// saysNewer fails unless said names form 2 and the gragas that writes it.
func saysNewer(t *testing.T, said string) {
	t.Helper()
	for _, part := range []string{"is of format 2", "a newer gragas writes it"} {
		if !strings.Contains(said, part) {
			t.Errorf("refused as %q, want it to say %q", said, part)
		}
	}
}

// unchanged fails for each file of w that is not as it was.
func unchanged(t *testing.T, w *porttest.World, before map[string]string) {
	t.Helper()
	for name, after := range upFiles(w) {
		if after != before[name] {
			t.Errorf("%s was changed to\n%s", name, after)
		}
	}
}

func TestInitWritesNothingOverALockOfForm2(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	names := []string{".gragas/pin.json", ".gragas/state.json", ".gragas/lock.json", ".gragas/history.jsonl"}
	lock, _ := w.File(root, ".gragas/lock.json")
	if err := w.Ports().Writer.Replace(root, ".gragas/lock.json", []byte(formTwo(t, lock))); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, n := range names {
		before[n], _ = w.File(root, n)
	}
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	second, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}, "run-2", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	out := second.Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil {
		t.Fatalf("init = %+v, want it refused", out)
	}
	saysNewer(t, out.Refusal.Observed())
	for _, n := range names {
		if after, _ := w.File(root, n); after != before[n] {
			t.Errorf("%s was changed to\n%s", n, after)
		}
	}
}

// TestPresetReadsALockOfForm2AndWritesNothingOverIt: the check of the placed
// files reads it as a lock of form 1, and the change that would write the lock
// is refused.
func TestPresetReadsALockOfForm2AndWritesNothingOverIt(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
	u.files = map[string]string{upLock: formTwo(t, presetHolds(t, u, ""))}
	w, _, check, change := presetIn(t, u)
	if _, err := check(); err != nil {
		t.Fatalf("the check of a lock of form 2: %v", err)
	}
	before := upFiles(w)
	ch, err := change()
	if err != nil {
		t.Fatal(err)
	}
	out := ch.Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil {
		t.Fatalf("the preset ended %+v, want it refused", out)
	}
	saysNewer(t, out.Refusal.Observed())
	unchanged(t, w, before)
}

func TestUpgradeWritesNothingOverALockOfForm2(t *testing.T) {
	t.Parallel()
	u := upMoved(t, waiversText(t, threeWaivers()))
	w := upWorld(t, u)
	lock, _ := w.File(upRepo, upLock)
	if err := w.Ports().Writer.Replace(upRepo, upLock, []byte(formTwo(t, lock))); err != nil {
		t.Fatal(err)
	}
	before := upFiles(w)
	ch, r, err := upgradeIn(t, w, u)
	switch {
	case err != nil:
		saysNewer(t, err.Error())
	case r != nil:
		saysNewer(t, r.Observed())
	default:
		t.Fatalf("got a change to apply: %+v", ch)
	}
	unchanged(t, w, before)
}

// TestNoCommandMakesALockOfForm2: a lock is of form 2 only while it lists
// files written, and no code but the lock's own names an entry of that list.
func TestNoCommandMakesALockOfForm2(t *testing.T) {
	t.Parallel()
	own := map[string]bool{"model/lock.go": true, "core/project/lock.go": true}
	err := filepath.WalkDir("../..", func(at string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(at, ".go") || strings.HasSuffix(at, "_test.go") {
			return err
		}
		data, err := os.ReadFile(at)
		if err == nil && strings.Contains(string(data), "WrittenFile{") && !own[strings.TrimPrefix(filepath.ToSlash(at), "../../")] {
			t.Errorf("%s makes an entry of the files written: no command writes form 2 yet", at)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
