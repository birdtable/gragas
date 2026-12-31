package root

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// lockedFiles is the files the lock record text names, as the cached copy at
// root in w holds them.
func lockedFiles(t *testing.T, w *porttest.World, root model.Root, text string) map[string]string {
	t.Helper()
	var lock model.LockRecord
	if err := json.Unmarshal([]byte(text), &lock); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range lock.First().Files {
		data, ok := w.File(root, f.Path)
		if !ok {
			t.Fatalf("the copy holds no %s", f.Path)
		}
		out[f.Path] = data
	}
	if len(out) == 0 {
		t.Fatalf("the lock names no file:\n%s", text)
	}
	return out
}

// TestAReadingCommandOverACopyThatChangedNamesWhatMendsIt: check, explain,
// tools and the plan of approve --from-lock, over a cached copy that is not the
// release the lock names, end not ready with exit code 4, on the line that puts
// the release back: fetch, whether or not the pin was bumped past it. status
// reads the lock's release too.
// Planted failure: upgrade named, which moves the lock and mends no copy.
func TestAReadingCommandOverACopyThatChangedNamesWhatMendsIt(t *testing.T) {
	t.Parallel()
	const lock = ".gragas/lock.json"
	set := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply"}
	planted := map[string]string{"planted.yaml": "x: 1\n"}
	for how, c := range map[string]struct {
		bumped     bool // whether the pin names 1.1.0, past the lock
		whole      bool // whether the copy still holds each file the lock names
		says, next string
	}{
		"the pin's copy": {says: "the cached release 1.0.0 of demo is not held to the lock, and is not read", next: "gragas fetch --apply"},
		"the lock's copy, a digest differs": {bumped: true,
			says: "the cached release 1.0.0 of demo is not held to the lock, and is not read", next: "gragas fetch --apply"},
		"the lock's copy, the sum alone differs": {bumped: true, whole: true,
			says: "the copy is not the tree the lock accepted, and is not read", next: "gragas fetch --apply"},
	} {
		for name, args := range map[string][]string{"check": {"check"}, "status": {"status"}, "explain": {"explain", "std.errors.2"}, "tools": {"tools"}, "approve": {"plugin", "approve", "--from-lock"}} {
			t.Run(name+"/"+how, func(t *testing.T) {
				t.Parallel()
				j, _ := releasedInit(t, nil, set...)
				if code := j.run(); code != exit.Done {
					t.Fatalf("init ends %d\n%s", code, j.told())
				}
				pin, held := j.file(pinPath), j.file(lock)
				w := j.sc.out
				got, err := w.Ports().Medium.Held(t.Context(), lineFrom, "1.0.0")
				if err != nil {
					t.Fatal(err)
				}
				files := lockedFiles(t, w, got.Root, held)
				if c.bumped {
					w.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", files)
					if _, err := w.Ports().Medium.Release(t.Context(), lineFrom, "1.1.0"); err != nil {
						t.Fatal(err)
					}
					at := pin
					if pin = strings.Replace(at, `"version": "1.0.0"`, `"version": "1.1.0"`, 1); pin == at {
						t.Fatalf("the pin's version was not found in it:\n%s", pin)
					}
				}
				copied := maps.Clone(planted)
				if c.whole {
					maps.Copy(copied, files)
				}
				w.Seed(string(got.Root), copied)
				w.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: pin, lock: held})
				if name == "approve" {
					fromTheRelease(j)
				}
				var out strings.Builder
				j.p.Args, j.p.Stdout = append(args, "--json"), &out
				code := j.run()
				var r coreapi.Result
				if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
					t.Fatalf("%v in:\n%s", err, out.String())
				}
				if code != exit.NotReady || r.Ended != string(model.NotReady) || r.Next != c.next || !strings.Contains(out.String(), c.says) {
					t.Errorf("exit %d, ends %q, next %q; want %d, not ready, %q, saying %q\n%s", code, r.Ended, r.Next, exit.NotReady, c.next, c.says, out.String())
				}
			})
		}
	}
}
