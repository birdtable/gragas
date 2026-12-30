package fs

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/birdtable/go-files/confine"
	files "github.com/birdtable/go-files/journal"
	"github.com/birdtable/go-files/lock"
	"github.com/birdtable/go-files/trust"

	"github.com/birdtable/gragas/internal/digest"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// FileJournal is the adapter of port.FileJournal over go-files' journal,
// which keeps the copies, writes the files and rolls a run back. This adapter
// names each root's journal folder in the state folder, judges it, and holds
// each path to what Writer holds one to. Tree is the Tree whose roots it
// writes in. Dir is the state folder, Mounts the configured mounts its walks
// trust and Roots the folders a clone carries, each as the Lock's.
type FileJournal struct {
	Tree   *Tree
	Dir    string
	Mounts []string
	Roots  func() ([]string, error)
	// as, when a test of this package sets it, is the account this process
	// is taken to run as, as Writer's.
	as func() string
}

// filesName is the name of root's journal folder in the state folder: the
// root's digest, as its lock is named (lockName).
func filesName(root model.Root) string { return digest.Hex([]byte(root)) + ".files" }

// opened is root's journal, the folder it was opened in, held open until
// close, and that folder's path.
type opened struct {
	j    *files.Journal
	dir  *os.Root
	path string
}

func (o opened) close(err error) error { return errClosed(err, o.dir.Close()) }

// open judges the state folder apart from the folders a clone carries, root
// among them, before anything is made there, makes it and root's journal
// folder where they are missing, private to this account, and opens the
// journal in it. A folder another account owns is refused as
// port.ErrNotOwner, and go-files refuses one another account may read or
// write.
func (f FileJournal) open(root model.Root) (opened, error) {
	if f.Dir == "" {
		return opened{}, errors.New("the file journal has no state folder")
	}
	apart, err := runApart(f.Dir, f.Roots, string(root))
	if err != nil {
		return opened{}, err
	}
	if err := privateDirApart(f.Dir, f.Mounts, apart); err != nil {
		return opened{}, err
	}
	path := filepath.Join(f.Dir, filesName(root))
	dir, err := hosttrust.Private(path, hosttrust.Subject{
		Name: "the file journal's folder", File: "the file journal's folder", Last: hosttrust.Folder, Bare: true,
		Point: "point this account's state folder elsewhere",
	}, hosttrust.Who{Mounts: f.Mounts, Apart: apart})
	if err != nil {
		return opened{}, fmt.Errorf("the file journal's folder %s: %w", path, err)
	}
	if err := mine("the file journal's folder", dir, f.as); err != nil {
		return opened{}, errClosed(err, dir.Close())
	}
	j, err := files.Open(dir, trust.Who{Mounts: f.Mounts, Apart: apart})
	if err != nil {
		return opened{}, errClosed(fmt.Errorf("the file journal in %s: %w", path, err), dir.Close())
	}
	return opened{j: j, dir: dir, path: path}, nil
}

// writable is root's folder, as the Tree holds it open, refused when another
// account owns it, as Writer refuses it.
func (f FileJournal) writable(root model.Root) (*os.Root, error) {
	folder, err := f.Tree.folder(root)
	if err != nil {
		return nil, err
	}
	if err := mine("the root", folder, f.as); err != nil {
		return nil, err
	}
	return folder, nil
}

// asPort is err, matching the port's sentinel too where go-files' refusal is
// one the port names.
func asPort(err error) error {
	var held lock.Held
	switch {
	case errors.As(err, &held):
		return fmt.Errorf("%w: %w", port.ErrHeld, err)
	case errors.Is(err, files.ErrOpen):
		return fmt.Errorf("%w: %w", port.ErrRunOpen, err)
	case errors.Is(err, files.ErrChanged):
		return fmt.Errorf("%w: %w", port.ErrFileChanged, err)
	case errors.Is(err, confine.ErrOutside):
		// A link, a swap or a second name go-files' change refused when it
		// opened the file, as the walk's own refusal reads.
		return offRoot{err}
	}
	return err
}

// Begin begins run on root through go-files' journal.
func (f FileJournal) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	fail := func(err error) error { return fmt.Errorf("begin run %s of %s: %w", run, root, asPort(err)) }
	folder, err := f.writable(root)
	if err != nil {
		return nil, fail(err)
	}
	o, err := f.open(root)
	if err != nil {
		return nil, fail(err)
	}
	c, err := o.j.Begin(run, folder, extra)
	if err != nil {
		return nil, o.close(fail(err))
	}
	return &fileChange{c: c, o: o, w: Writer{Tree: f.Tree, as: f.as}, root: root}, nil
}

// Recover rolls back root's open run through go-files' journal.
func (f FileJournal) Recover(root model.Root) (err error) {
	fail := func(err error) error { return fmt.Errorf("recover the file journal of %s: %w", root, asPort(err)) }
	folder, err := f.writable(root)
	if err != nil {
		return fail(err)
	}
	o, err := f.open(root)
	if err != nil {
		return fail(err)
	}
	defer func() { err = o.close(err) }()
	if err := o.j.Recover(folder); err != nil {
		return fail(err)
	}
	return nil
}

// Runs answers go-files' runs of root's journal in the model's terms.
func (f FileJournal) Runs(root model.Root) (out []model.FileRun, err error) {
	fail := func(err error) error { return fmt.Errorf("read the file journal of %s: %w", root, asPort(err)) }
	if _, err := f.Tree.folder(root); err != nil {
		return nil, fail(err)
	}
	// A root with no journal has none, and a read makes no folder.
	if none, err := f.none(root); err != nil {
		return nil, fail(err)
	} else if none {
		return nil, nil
	}
	o, err := f.open(root)
	if err != nil {
		return nil, fail(err)
	}
	defer func() { err = o.close(err) }()
	runs, err := o.j.Runs()
	if err != nil {
		return nil, fail(err)
	}
	for _, r := range runs {
		run := model.FileRun{ID: r.ID, Outcome: r.Outcome, Began: r.Began.Unix(), Extra: r.Extra}
		for _, k := range r.Kept {
			run.Kept = append(run.Kept, model.FileKept{
				Path: k.Name, At: filepath.Join(o.path, filepath.FromSlash(k.Copy)), Existed: k.Existed,
				Before: hexOf(k.Before), After: hexOf(k.After),
			})
		}
		out = append(out, run)
	}
	return out, nil
}

// hexOf is a digest of go-files' journal in lower-case hex, "" for the zero
// one, which is no file.
func hexOf(s [32]byte) string {
	if s == ([32]byte{}) {
		return ""
	}
	return hex.EncodeToString(s[:])
}

// none is whether root has no journal folder: the state folder is judged as
// every call judges it, and then a folder that is not there is no journal,
// never one made to be looked in.
func (f FileJournal) none(root model.Root) (bool, error) {
	if f.Dir == "" {
		return false, errors.New("the file journal has no state folder")
	}
	if _, err := runApart(f.Dir, f.Roots, string(root)); err != nil {
		return false, err
	}
	_, err := os.Lstat(filepath.Join(f.Dir, filesName(root)))
	return errors.Is(err, fs.ErrNotExist), nil
}

// Forget removes an ended run of root through go-files' journal, and with the
// run "" only what a stopped Forget left.
func (f FileJournal) Forget(root model.Root, run string) (err error) {
	fail := func(err error) error {
		if run == "" {
			return fmt.Errorf("remove the copies a stopped forget left of %s: %w", root, asPort(err))
		}
		return fmt.Errorf("forget run %s of %s: %w", run, root, asPort(err))
	}
	if _, err := f.Tree.folder(root); err != nil {
		return fail(err)
	}
	if run == "" {
		if none, err := f.none(root); err != nil {
			return fail(err)
		} else if none {
			return nil
		}
	}
	o, err := f.open(root)
	if err != nil {
		return fail(err)
	}
	defer func() { err = o.close(err) }()
	err = o.j.Forget(run)
	if run == "" {
		err = pastNoRun(err)
	}
	if err != nil {
		return fail(err)
	}
	return nil
}

// pastNoRun is what go-files' Forget of a run its journal does not hold says
// past that: nil once the folders of copies no run names are gone. It joins
// fs.ErrNotExist with a folder it could not remove, and that with a lock it
// could not let go, so each stays an error here though all of them match
// fs.ErrNotExist; an error of another form is answered whole.
func pastNoRun(err error) error {
	type joined interface{ Unwrap() []error }
	all, ok := err.(joined) // the join itself: one below a wrap is looked for next
	if !ok {
		if !errors.As(err, &all) || !slices.Contains(all.Unwrap(), fs.ErrNotExist) {
			return err
		}
	}
	parts := all.Unwrap()
	word := slices.Index(parts, fs.ErrNotExist) // the word itself: what matches it may be a folder not removed
	var rest []error
	for i, e := range parts {
		if i != word {
			rest = append(rest, pastNoRun(e))
		}
	}
	return errors.Join(rest...)
}

// fileChange is a live run: go-files' change, its journal's folder held open,
// and the Writer whose checks each path passes first. failed is the first
// operation that failed here or there, and ended whether the run is over.
type fileChange struct {
	c      *files.Change
	o      opened
	w      Writer
	root   model.Root
	failed error
	ended  bool
}

var errChangeEnded = errors.New("the change is ended, and takes no more")

func (c *fileChange) usable() error {
	switch {
	case c.ended:
		return errChangeEnded
	case c.failed != nil:
		return fmt.Errorf("the change failed, and takes no more until RollBack: %w", c.failed)
	}
	return nil
}

// op runs one operation on the file at path: the path is held to Writer's
// names, walked with no link followed and refused when it holds anything but a
// file, and its folder is made when parent is set, before do hands the path to
// go-files.
func (c *fileChange) op(verb, path string, parent bool, do func() error) error {
	if err := c.usable(); err != nil {
		return fmt.Errorf("%s %s: %w", verb, path, err)
	}
	err := func() error {
		s, name, err := c.w.at(c.root, path)
		if err != nil {
			return err
		}
		old, err := s.walk(verb, path, name)
		if err != nil {
			return err
		}
		if old != nil && !old.Mode().IsRegular() {
			return fmt.Errorf("it is a %s, not a file", kindOf(old.Mode()))
		}
		if old == nil && parent {
			if err := s.parent(name); err != nil {
				return s.refused(verb, path, name, err)
			}
		}
		return do()
	}()
	if err != nil {
		c.failed = fmt.Errorf("%s %s: %w", verb, path, asPort(err))
		return c.failed
	}
	return nil
}

// Replace replaces the file through go-files' change, with the options Writer
// gives its own write.
func (c *fileChange) Replace(path string, data []byte, holds string) error {
	// Under a condition the file must be there, so no folder is made for it.
	return c.op("replace", path, holds == "", func() error {
		opts := []files.Option{files.KeepMode(), files.Shared(), files.KeepOwner()}
		if holds != "" {
			var sum [32]byte
			// The length is judged first: hex.Decode writes past sum on a longer one.
			b, err := hex.DecodeString(holds)
			if err != nil || len(b) != len(sum) {
				return fmt.Errorf("%q is no SHA-256 in hex: %w", holds, errors.Join(err, fs.ErrInvalid))
			}
			copy(sum[:], b)
			opts = append(opts, files.IfHolds(sum))
		}
		err := c.c.Replace(path, data, opts...)
		if r := replaceRefused(path, err); r != nil {
			return r
		}
		if err != nil {
			return fmt.Errorf("change replace: %w", err)
		}
		return nil
	})
}

// Append appends through go-files' change.
func (c *fileChange) Append(path string, data []byte) error {
	return c.op("append", path, true, func() error { return c.c.Append(path, data) })
}

// Remove removes through go-files' change.
func (c *fileChange) Remove(path string) error {
	return c.op("remove", path, false, func() error { return c.c.Remove(path) })
}

// Done ends the run done. One whose end could not be written leaves the
// change failed, for RollBack.
func (c *fileChange) Done() error {
	if err := c.usable(); err != nil {
		return fmt.Errorf("end the run: %w", err)
	}
	if err := c.c.Done(); err != nil {
		c.failed = fmt.Errorf("end the run: %w", asPort(err))
		return c.failed
	}
	c.ended = true
	return c.o.close(nil)
}

// RollBack rolls the run back through go-files' change, which lets its lock
// go however it ends.
func (c *fileChange) RollBack() error {
	if c.ended {
		return fmt.Errorf("roll back: %w", errChangeEnded)
	}
	c.ended = true
	err := c.c.RollBack()
	if err != nil {
		err = fmt.Errorf("roll back: %w", asPort(err))
	}
	return c.o.close(err)
}
