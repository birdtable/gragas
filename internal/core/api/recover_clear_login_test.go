package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// folderSaid is dir, with what is written on to it, as an answer says it.
func folderSaid(dir string, hidden bool) string {
	if hidden {
		return "(not shown: it may hold a login)"
	}
	return dir
}

// neverRolledBack is a journal whose open run cannot be rolled back.
type neverRolledBack struct{ port.FileJournal }

func (neverRolledBack) Recover(root model.Root) error {
	return fmt.Errorf("recover the file journal of %s: the disk is full", root)
}

// sweeps is a sandbox whose sweep leaves the folders inUse.
type sweeps struct {
	port.Sandbox
	inUse []string
}

func (s sweeps) Sweep() (int, []string, error) { return 0, slices.Clone(s.inUse), nil }

// TestARecoveryAndACacheClearSayNoLoginOfAFolder: where a folder is named like
// a login, the reason a recovery or a clear gives, and the scratch folders a
// clear leaves, say that the folder is not shown. The run, the lock and its time
// stay as they are, and so does the whole answer for any other folder.
//
// Risk: a password in a folder's name stays in a build's log.
func TestARecoveryAndACacheClearSayNoLoginOfAFolder(t *testing.T) {
	t.Parallel()
	for name, folder := range map[string]struct {
		dir    string
		hidden bool
	}{
		"a login with no scheme":        {"/work/someone:zq12pw9k@host.example", true},
		"a login with a scheme":         {"/work/https:/someone:zq12pw9k@host.example/r", true},
		"an ordinary folder":            {"/work/a-project", false},
		"a mail address":                {"/work/me@host.example", false},
		"a folder with a version in it": {"/work/npm:alias@1.2.3", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := func() (*porttest.World, port.Ports, model.Root) {
				j := newJournalWorld(t, nil)
				root := j.w.Seed(folder.dir, map[string]string{"a.txt": "old"})
				return j.w, j.ports, root
			}
			held := func(root model.Root) string {
				return fmt.Sprintf("the root lock of %q is held by another run since %d", folderSaid(string(root), folder.hidden), now-5)
			}
			ask := coreapi.RecoverAsk{Run: "rec1", Engine: "t"}

			w, p, root := world()
			w.HoldLock(root, model.RootLock, now-5)
			cleared, err := coreapi.CacheClear(t.Context(), p, root, keepAge, nil)
			if err != nil || cleared.Word != model.Busy || cleared.Observed != held(root) {
				t.Errorf("a clear under a held lock: %+v, %v, want busy with %q", cleared, err, held(root))
			}
			got, err := coreapi.JournalRecover(t.Context(), p, root, ask)
			if err != nil || got.Word != model.Busy || got.Observed != held(root) {
				t.Errorf("a recovery under a held lock: %+v, %v, want busy with %q", got, err, held(root))
			}

			_, p, root = world()
			if _, err := p.FileJournal.Begin(root, "r1", nil); err != nil {
				t.Fatal(err)
			}
			p.FileJournal = neverRolledBack{p.FileJournal}
			got, err = coreapi.JournalRecover(t.Context(), p, root, ask)
			why := "recover: run r1 () was interrupted and is still open: recover the file journal of " +
				folderSaid(string(root)+":", folder.hidden) + " the disk is full"
			if err != nil || got.Word != model.Failed || got.Why != why {
				t.Errorf("a recovery that fails: %+v, %v, want failed with %q", got, err, why)
			}

			_, p, root = world()
			p.Sandbox = sweeps{p.Sandbox, []string{folder.dir + "/scratch/1", "/cache/scratch/2"}}
			cleared, err = coreapi.CacheClear(t.Context(), p, root, keepAge, nil)
			left := []string{folderSaid(folder.dir+"/scratch/1", folder.hidden), "/cache/scratch/2"}
			if err != nil || cleared.Word != model.Done || !slices.Equal(cleared.InUse, left) {
				t.Errorf("a clear that leaves a folder in use: %+v, %v, want done with %q left", cleared, err, left)
			}
		})
	}
}

// TestARecoveryOfAnotherAccountsFolderSaysNoLogin: a recovery refused by the
// lock says why without the login the folder is named like, and what to type.
//
// Risk: a password in a folder's name stays in a build's log.
func TestARecoveryOfAnotherAccountsFolderSaysNoLogin(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, nil)
	root := j.w.Seed("/work/someone:zq12pw9k@host.example", nil)
	p := j.ports
	p.Lock = notMyFolder{p.Lock}
	got, err := coreapi.JournalRecover(t.Context(), p, root, coreapi.RecoverAsk{Run: "rec1", Engine: "t"})
	const why = "the folder (not shown: it may hold a login) is another account's"
	const hint = "type gragas journal recover --apply again as the account that owns that folder"
	if err != nil || got.Word != model.Refused || got.Observed != why || got.Hint != hint {
		t.Errorf("got %+v, %v, want refused with %q and %q", got, err, why, hint)
	}
}

// notMyFolder is a lock in a folder of another account.
type notMyFolder struct{ port.Lock }

func (notMyFolder) Take(_ context.Context, root model.Root, _ model.Lock) (model.Hold, error) {
	return model.Hold{}, notMineError{errors.New("the folder " + string(root) + " is another account's")}
}

// notMineError is its words, and matches port.ErrNotOwner.
type notMineError struct{ error }

func (notMineError) Is(target error) bool { return target == port.ErrNotOwner }

func (sweeps) Floor() model.Level { return model.Isolated }
