package coreapi_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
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
// the yes writes the lock with the rows and with the files of the tools and the
// files written through commands that it held, byte for byte. After that there is
// nothing to do.
//
// Risk: a project that no command brings its rows to. Planted: a lock that
// lacks rows refused as one that says something else; the files written through
// commands left out.
func TestInitWritesTheRowsALockLacks(t *testing.T) {
	t.Parallel()
	b := bringers("", "")["init"](t, map[string]string{ownAt: ownText})
	approvesShipped(b.w, b.tree)
	if out := b.change(t).Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("the first init = %+v", out)
	}
	first, _ := b.w.File(b.root, unrowedLock)
	pin, _ := b.w.File(b.root, ".gragas/pin.json")
	first = lockWith(t, first, func(l *model.LockRecord) {
		if len(l.Tools) == 0 {
			t.Fatal("the lock lists no file of a tool")
		}
		l.Written = []model.WrittenFile{{Path: "docs/written.md", Digest: model.Digest("sha256:" + strings.Repeat("a", 64)), Plugin: "standin"}}
	})
	older := lockWith(t, first, func(l *model.LockRecord) {
		l.Plugins = slices.DeleteFunc(l.Plugins, func(r model.LockPlugin) bool { return r.Name == "other" })
	})
	if older == first {
		t.Fatal("the lock names no plugin called other")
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

// TestTheStepsOverALockThatLacksARowEndInAWholeOne: from a project whose lock
// lacks the row of a plugin, whose pin names another release than that lock and
// whose machine approved nothing, each run's own next step, taken one after
// another, ends in a lock with a row for each plugin, each approved, and in no
// approval of a plugin the lock doesn't name.
//
// Risk: a run that ends on a command that ends on the same run. Planted: upgrade
// as the step where the pin names another release.
func TestTheStepsOverALockThatLacksARowEndInAWholeOne(t *testing.T) {
	t.Parallel()
	const pinAt = ".gragas/pin.json"
	made := bringers("", "")["init"](t, map[string]string{ownAt: ownText, ".git": "gitdir: elsewhere\n"})
	approvesShipped(made.w, made.tree)
	if out := made.change(t).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the first init = %+v", out)
	}
	files := heldFiles(t, made.w, made.root)
	pin, whole := files[pinAt], files[unrowedLock]
	files[unrowedLock] = lockWith(t, whole, func(l *model.LockRecord) { l.Plugins = nil })
	files[pinAt] = strings.NewReplacer(`"`+made.ver+`"`, `"9.9.9"`, made.hash, porttest.TreeSum(map[string]string{"a.txt": "another release"})).Replace(pin)
	if files[pinAt] == pin {
		t.Fatal("the pin has not moved")
	}
	b := bringers("", "")["init"](t, files)
	p := b.w.Ports()
	held := coreapi.NewPinnedBundles(coreapi.PinnedSource{
		Own: &porttest.Bundles{}, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: p.Medium, Remote: p.Remote}, nil },
		Cache: releasesCache, PinFile: pinAt, Lock: unrowedLock,
	})
	_, err := coreapi.ShowLock(t.Context(), held, p.Trust, p.Tree, b.root)
	next, _ := coreapi.PluginNext(err)
	if !coreapi.PluginProse(err) || !strings.Contains(next, " "+b.ver+" ") || !strings.Contains(next, b.hash) || !strings.Contains(next, "gragas init") {
		t.Fatalf("ends on %q, saying %v; want the release the lock holds, and init", next, err)
	}
	if err := p.Writer.Replace(b.root, pinAt, []byte(pin)); err != nil {
		t.Fatal(err)
	}
	if _, err = coreapi.ShowLock(t.Context(), held, p.Trust, p.Tree, b.root); err == nil {
		t.Fatal("the lock is shown for approval with a plugin left out")
	}
	if next, _ := coreapi.PluginNext(err); next != "gragas init" || coreapi.PluginProse(err) {
		t.Fatalf("with the pin put back it ends on %q, want init's line", next)
	}
	out := b.change(t).Apply(t.Context(), "")
	if out.Word != model.Done {
		if out.Refusal == nil || out.Refusal.Hint() != b.line(t) {
			t.Fatalf("init ends %s: %+v, %v; want done, or the line that approves the release's plugins", out.Word, out.Refusal, out.Cause)
		}
		approvesShipped(b.w, b.tree) // the yes of that line
		if out = b.change(t).Apply(t.Context(), ""); out.Word != model.Done {
			t.Fatalf("init after the approval ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
		}
	}
	if now, _ := b.w.File(b.root, unrowedLock); now != whole {
		t.Errorf("the lock is now\n%s\nwant\n%s", now, whole)
	}
	shown, err := coreapi.ShowLock(t.Context(), held, p.Trust, p.Tree, b.root)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := coreapi.LockRows(shown)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := coreapi.ApproveLock(t.Context(), held, p.Trust, p.Tree, b.root, sum); err != nil {
		t.Fatal(err)
	}
	rows := map[model.Digest]bool{}
	for _, a := range shown {
		rows[a.Digest] = true
		if ok, err := p.Trust.Approved(t.Context(), a.Digest); err != nil || !ok {
			t.Errorf("%s@%s is not approved: %v", a.Name, a.Version, err)
		}
	}
	for _, a := range b.w.Approvals() {
		if !rows[a.Digest] {
			t.Errorf("%s is approved, and the lock has no row for it", a.Ref)
		}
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
