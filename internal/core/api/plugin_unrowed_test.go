package coreapi_test

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const unrowedLock = ".gragas/lock.json"

// lockWith is the lock in text, changed by edit.
func lockWith(t *testing.T, text string, edit func(*model.LockRecord)) string {
	t.Helper()
	lock, err := project.ReadLockRecord(unrowedLock, []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	edit(&lock)
	out, err := project.WriteLockRecord(lock)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestInitWritesTheRowsALockLacks: over a project whose lock lacks the row of a
// plugin of its release, init plans the lock and leaves the pin as it is, and
// the yes writes the very lock the first init wrote. After that there is nothing
// to do.
//
// Risk: a project that no command brings its rows to. Planted: a lock that
// lacks rows refused as one that says something else.
func TestInitWritesTheRowsALockLacks(t *testing.T) {
	t.Parallel()
	b := bringers("", "")["init"](t, map[string]string{ownAt: ownText})
	approvesShipped(b.w, b.tree)
	if out := b.change(t).Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("the first init = %+v", out)
	}
	first, _ := b.w.File(b.root, unrowedLock)
	pin, _ := b.w.File(b.root, ".gragas/pin.json")
	older := lockWith(t, first, func(l *model.LockRecord) { l.Plugins = nil })
	if older == first {
		t.Fatal("the lock names no plugin")
	}
	if err := b.w.Ports().Writer.Replace(b.root, unrowedLock, []byte(older)); err != nil {
		t.Fatal(err)
	}
	shown, ok := b.change(t).Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v, %v", shown.Refusal, shown.Cause)
	}
	if said := strings.Join(shown.Plan.Sections[0].Lines, "\n"); !strings.Contains(said, unrowedLock+" lacks the row of a plugin of the release") {
		t.Errorf("the plan says\n%s\nwant the row the lock lacks", said)
	}
	if out := b.change(t).Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
	}
	if now, _ := b.w.File(b.root, unrowedLock); now != first {
		t.Errorf("the lock is now\n%s\nwant\n%s", now, first)
	}
	if now, _ := b.w.File(b.root, ".gragas/pin.json"); now != pin {
		t.Errorf("the pin is now\n%s\nwant\n%s", now, pin)
	}
	if out := b.change(t).Apply(t.Context(), ""); out.Word != model.Done || !out.Nothing {
		t.Errorf("a further init ends %s, %+v; want nothing to do", out.Word, out.Refusal)
	}
}

// TestNoApprovalFillsARowTheLockLacks: with each plugin of the lock approved and
// one of the release without a row, a check ends not ready on init, and the
// approval of the lock shows nothing and records nothing, whatever digest is
// given.
//
// Risk: a plugin approved that the lock doesn't name. Planted: the rows read from
// the release's copy.
func TestNoApprovalFillsARowTheLockLacks(t *testing.T) {
	t.Parallel()
	ships, rows := shippedBoth()
	held, b, _, _ := pinnedWith(t, ships, rows, func(files map[string]string) {
		files[unrowedLock] = lockWith(t, files[unrowedLock], func(l *model.LockRecord) {
			l.Files = append(l.Files, model.LockFile{Path: "plugins/yan/2.0.0/plugin.json", Digest: "sha256:" + strings.Repeat("0", 64)})
		})
	})
	for _, row := range rows {
		held.SeedApproval(model.Approval{Digest: model.Digest(row.Digest), Ref: row.Name + "@" + row.Version})
	}
	had := len(held.Approvals())
	w, l, ask := releaseWorld(t, testedAt("0.1.0"), "2.5.0", "0.2.0")
	p := w.Ports()
	p.Bundles, p.Trust = b, held.Ports().Trust
	ask.Plugins.Root = "/proj"
	_, checked := coreapi.CheckProjectLoaded(t.Context(), p, l, ask)
	shown, asked := coreapi.ShowLock(t.Context(), b, p.Trust, held.Ports().Tree, "/proj")
	_, given := coreapi.ApproveLock(t.Context(), b, p.Trust, held.Ports().Tree, "/proj", "sha256:"+model.Digest(strings.Repeat("0", 64)))
	for by, err := range map[string]error{"the check": checked, "the plan": asked, "the approval": given} {
		gap, ok := errors.AsType[*coreapi.UnrowedLock](err)
		if !ok || gap.Next != "gragas init" || !strings.HasSuffix(gap.Error(), ": it lacks yan 2.0.0") {
			t.Errorf("%s ends on %v, want the plugin without a row, and init", by, err)
		}
	}
	if len(shown) != 0 || len(held.Approvals()) != had {
		t.Errorf("shown %v, approvals %v; want none shown and none recorded", shown, held.Approvals())
	}
}

// TestInitLeavesALockItCannotAddTheRowsTo: over a lock that lacks the row of a
// plugin, an init that says something else than the pin is refused by its flag,
// and one over a lock of another release than the pin's ends as over any file
// that says something else. Neither changes a file.
//
// Risk: a release or a key changed under the name of a missing row. Planted: a
// kept pin not compared with the answers; the lock's release not compared with
// the pin's.
func TestInitLeavesALockItCannotAddTheRowsTo(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		lock func(*model.LockRecord)
		form func(*coreapi.ProjectInit)
		says string
	}{
		"another answer than the pin": {
			lock: func(*model.LockRecord) {},
			form: func(f *coreapi.ProjectInit) { f.Kinds = []string{"service"} },
			says: "something else with --kinds",
		},
		"a lock of another release": {
			lock: func(l *model.LockRecord) { l.Version = "0.8.0" },
			form: func(*coreapi.ProjectInit) {},
			says: unrowedLock + " is already there and says something else",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := unlocked(t, func(string) map[string]string { return map[string]string{} })
			if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
				t.Fatalf("the first init ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
			}
			first, _ := w.File(root, unrowedLock)
			older := lockWith(t, first, func(l *model.LockRecord) {
				l.Files = append(l.Files, model.LockFile{Path: "plugins/yan/2.0.0/plugin.json", Digest: "sha256:" + strings.Repeat("0", 64)})
				c.lock(l)
			})
			if err := w.Ports().Writer.Replace(root, unrowedLock, []byte(older)); err != nil {
				t.Fatal(err)
			}
			before := heldFiles(t, w, root)
			c.form(&f)
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			said := fmt.Sprint(out.Cause)
			if out.Refusal != nil {
				said = out.Refusal.Observed()
			}
			if out.Word == model.Done || !strings.Contains(said, c.says) {
				t.Errorf("ends %s, saying %q; want it stopped with %q", out.Word, said, c.says)
			}
			if !maps.Equal(heldFiles(t, w, root), before) {
				t.Error("the refused init changed the project's files")
			}
		})
	}
}
