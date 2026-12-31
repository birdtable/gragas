package coreapi_test

import (
	"slices"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// killedOnceItWrote leaves an open run of line in root that wrote the lock as
// edit makes it, and no more.
func killedOnceItWrote(t *testing.T, w *porttest.World, root model.Root, line string, edit func(*model.LockRecord)) {
	t.Helper()
	run, err := w.Ports().FileJournal.Begin(root, "killed-1", extraOf(t, model.RunExtra{Command: line, Plan: "ab"}))
	if err != nil {
		t.Fatal(err)
	}
	was, _ := w.File(root, project.LockPath)
	now := lockWith(t, was, edit)
	if now == was {
		t.Fatal("the killed run changed nothing in the lock")
	}
	if err := run.Replace(project.LockPath, []byte(now), ""); err != nil {
		t.Fatal(err)
	}
	w.Kill(root)
}

// withNoRootFile takes the file at the project's root out of the lock.
func withNoRootFile(l *model.LockRecord) {
	l.Tools = slices.DeleteFunc(l.Tools, func(f model.LockFile) bool { return f.Path == "standin.conf" })
}

// endsDone holds out to a run that is done and rolled the killed one back.
func endsDone(t *testing.T, w *porttest.World, root model.Root, out coreapi.Outcome) {
	t.Helper()
	if out.Word != model.Done || out.Nothing || len(out.Recovered) != 1 {
		t.Fatalf("the run ended %q with %d runs rolled back, nothing to write %v: %s, %v; want done with one", out.Word, len(out.Recovered), out.Nothing, said(out.Refusal), out.Cause)
	}
	if open := openRuns(t, w, root); len(open) != 0 {
		t.Errorf("open runs %v, want none", open)
	}
}

// TestAnOptOutAfterAKilledOneTakesTheListedFiles: an opt-out killed once the lock
// no longer lists the harness's files is typed again, and that run rolls the
// first back, takes the files and ends done.
//
// Risk: the files a run may write are read from the lock the killed run left,
// so the line that mends the project ends refused.
func TestAnOptOutAfterAKilledOneTakesTheListedFiles(t *testing.T) {
	t.Parallel()
	const root, at = model.Root("/proj"), ".harness/rules/INDEX.md"
	ships, rows := shippedBoth()
	w, b, _, _ := pinnedWith(t, ships, rows, func(files map[string]string) {
		optedInto(t)(files)
		files[at] = "index\n"
	})
	w.SeedSchemas("v3/history.schema.json")
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	killedOnceItWrote(t, w, root, "gragas init --no-agents fixture --apply", func(l *model.LockRecord) { l.Written = nil })

	ch := coreapi.AgentsOut(withBundles(w.Ports(), b), root, []string{"fixture"},
		coreapi.Lines{Command: "gragas init --no-agents fixture", Applies: "gragas init --no-agents fixture --apply", Who: "gragas init"}, "run-2", "v0.0.0-test")
	ch.Confirm("fixture")
	endsDone(t, w, root, ch.Apply(t.Context(), ""))
	if _, there := w.File(root, at); there {
		t.Errorf("%s is still there", at)
	}
}

// TestAPresetAfterAKilledRunWritesTheFileAtTheRoot: a run killed once the lock no
// longer holds the file at the project's root is rolled back by the next preset,
// which writes that file again and ends done.
//
// Risk: as above, for the files at the root, which no pattern covers.
func TestAPresetAfterAKilledRunWritesTheFileAtTheRoot(t *testing.T) {
	t.Parallel()
	w, _, f := rootingWorld(t)
	root := w.Seed("setup", map[string]string{".git": "gitdir: elsewhere\n"})
	hosted(w, root)
	rooting(w, root)
	c := newProjectInit(t, w, root, f, true)
	c.Preview(t.Context())
	c.TakeRoot(c.RootOffers()[0])
	if out := c.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("init = %+v %+v", out, out.Refusal)
	}
	gone, err := w.Ports().FileJournal.Begin(root, "gone-1", extraOf(t, model.RunExtra{Command: "gone", Plan: "ab"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := gone.Remove("standin.conf"); err != nil {
		t.Fatal(err)
	}
	if err := gone.Done(); err != nil {
		t.Fatal(err)
	}
	killedOnceItWrote(t, w, root, "gragas preset --apply", withNoRootFile)

	p, refused, err := coreapi.PresetProject(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas preset", Applies: "gragas preset --apply", Who: testWho, Run: "run-9"}, string(root), pinFile, presetAsk(w, root))
	if err != nil || refused != nil {
		t.Fatal(said(refused), err)
	}
	endsDone(t, w, root, p.Apply(t.Context(), ""))
	if _, there := w.File(root, "standin.conf"); !there {
		t.Error("the file at the root was not written again")
	}
}

// TestASwitchMovesTheFileAtTheRootTheLockHolds: a switch builds the root file of
// the target and holds it, as an upgrade does, and after a killed run that took
// the file out of the lock it does the same.
//
// Risk: a project that holds a root file can't leave its rulebook for another.
func TestASwitchMovesTheFileAtTheRootTheLockHolds(t *testing.T) {
	t.Parallel()
	ships := func(text string) func(map[string]string) {
		return func(files map[string]string) {
			shipsPlugin(t, files, "standin", places, append(mergesOwn(), `"needs": []`, `"needs": ["root-file"]`,
				`"warning": false, `, `"warning": false, "root_file": "standin.conf", "config": {"files": ["standin.conf"], "beside": ["package.json"]}, `)...)
			files["presets/standin/standin.conf"] = text
		}
	}
	for name, killed := range map[string]bool{"with no run open": false, "after a killed run": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := swProject{ships: ships("old\n"), target: func(files map[string]string) { files["presets/standin/standin.conf"] = "new\n" }}
			left := s.left(t)
			held := digest.Prefixed([]byte("old\n"))
			s.files = map[string]string{placedAt: "old\n", "standin.conf": "old\n", upLock: lockWith(t, upLockOf("1.0.0", porttest.TreeSum(left), left), func(l *model.LockRecord) {
				l.Tools = []model.LockFile{{Path: placedAt, Digest: held}, {Path: "standin.conf", Digest: held}}
			})}
			s.plant = func(w *porttest.World) {
				rooting(w, rootOf(t, w))
				approvesShipped(w, s.arrived(t))
			}
			w := s.world(t)
			if killed {
				killedOnceItWrote(t, w, upRepo, "gragas switch --apply", withNoRootFile)
			}
			out := s.change(t, w).Apply(t.Context(), "")
			if killed {
				endsDone(t, w, upRepo, out)
			} else if out.Word != model.Done {
				t.Fatalf("the switch ended %q: %s, %v; want done", out.Word, said(out.Refusal), out.Cause)
			}
			if got, _ := w.File(upRepo, "standin.conf"); got != "new\n" {
				t.Errorf("the root file holds %q, want the target's", got)
			}
			if got := lockTools(t, w, upRepo)["standin.conf"]; got != digest.Prefixed([]byte("new\n")) {
				t.Errorf("the lock holds the root file at %q", got)
			}
		})
	}
}
