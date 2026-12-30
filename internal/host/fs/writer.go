package fs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/birdtable/gragas/internal/tally"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/write"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Writer is the adapter of port.Writer: it replaces a file whole and removes
// one, inside the roots its Tree opened and nowhere else (cli.commands.4).
// Tree is the Tree whose roots it writes in, which the wiring always gives it
// (arch.ports.5). The FileJournal's changes use its checks for each path.
type Writer struct {
	Tree *Tree
	// as, when a test of this package sets it, is the account Replace takes
	// this process to run as, in go-files' trust form ("uid:N" or a SID), so
	// a test sees another account's root refused without a second account.
	// It is never set outside a test binary.
	as func() string
	// step, when a test of this package sets it, is told each step of a
	// replace, so a test kills the run there. It is read only under
	// testing.Testing().
	step steps
}

// steps is told where a replace is: "temp" once the file aside is made and
// holds none of the new bytes, "written" once it holds them all and is
// flushed, before the rename, and "placed" once the rename is made and the
// folder flushed.
type steps func(at string)

// Write tells "temp": go-files reads the new file's bytes once the file aside
// is there, and hands them to it after this.
func (s steps) Write(p []byte) (int, error) {
	s("temp")
	return len(p), nil
}

// Replace makes the file at path in root hold data, through go-files'
// write.FileIn in its reader form, write.FileFromIn, which FileIn is
// (gate/shared.json): the new file is written aside in the same
// folder, given the old file's owner and mode, flushed, renamed over the old
// one, and then the folder's record of the rename is flushed (cli.commands.23,
// store.state-files.2). A reader sees the old file or the new one, never half
// of either, and a run killed before the rename leaves the old file as it
// was. A link, a folder or anything that is not a file at path is refused,
// never written over.
//
// The path is walked with no link followed, and the file's folder is then
// opened by handle and checked to be the folder walked; the write works inside
// that handle, so a folder swapped on the way after the walk is never
// followed, inside the root or out of it. A root another account
// owns is refused before anything, as port.ErrNotOwner, and root running over
// another account's tree is no exception.
func (w Writer) Replace(root model.Root, path string, data []byte) error {
	defer tally.Start("write", path)()
	return w.replace(root, path, bytes.NewReader(data))
}

// ReplaceFrom is Replace with the file's bytes read from src until io.EOF,
// through go-files' write.FileFromIn (gate/shared.json), which streams them
// into the file written aside, so a file of any size, the store's speed copy
// among them, is never held in memory whole. Its walk, its folder, its
// options and its refusals are Replace's, in the same order. An error from
// src is returned matching it by errors.Is and leaves the old file as it was
// and no file aside; a nil src is refused before anything is walked or made.
func (w Writer) ReplaceFrom(root model.Root, path string, src io.Reader) error {
	if src == nil {
		return fmt.Errorf("replace %s: no reader gives the file's bytes: %w", path, fs.ErrInvalid)
	}
	return w.replace(root, path, src)
}

// replace is Replace and ReplaceFrom, with the file's bytes read from src.
func (w Writer) replace(root model.Root, path string, src io.Reader) (err error) {
	s, name, err := w.at(root, path)
	if err != nil {
		return fmt.Errorf("replace: %w", err)
	}
	if err := mine("the root", s.root, w.as); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	old, err := s.walk("replace", path, name)
	if err != nil {
		return err
	}
	if old != nil && !old.Mode().IsRegular() {
		return fmt.Errorf("replace %s: it is a %s, and only a file is replaced", path, kindOf(old.Mode()))
	}
	if err := s.parent(name); err != nil {
		return s.refused("replace", path, name, err)
	}
	dir, base, err := s.folderOf("replace", path, name)
	if err != nil {
		return err
	}
	defer func() { err = errClosed(err, dir.Close()) }()
	opts := options()
	told := w.step != nil && testing.Testing()
	if told {
		src = io.TeeReader(src, w.step)
		opts = append(opts, write.Check(func(*os.File) error { w.step("written"); return nil }))
	}
	err = write.FileFromIn(dir, base, src, opts...)
	if told && err == nil {
		w.step("placed")
	}
	if r := replaceRefused(path, err); r != nil {
		return r
	}
	if err != nil {
		return s.fail("replace", path, name, err)
	}
	return nil
}

// replaceRefusals are go-files' refusals of a Replace the store names, each
// with its words. ErrNoFileIndex is a volume, or a file, whose file index
// cannot tell the file written from one put in its place, so go-files cannot
// tell whether the file there is the one written; its own words say whether
// it is in place.
func replaceRefusals() []struct {
	is  error
	why string
} {
	return []struct {
		is  error
		why string
	}{
		{write.ErrNotDurable, "the file is in place, but its folder could not be flushed, so a power cut now could bring back the old one"},
		{write.ErrNoOwner, "the file there is another account's, and a new file would be this account's and lock that owner out, so nothing is written"},
		{write.ErrNoFileIndex, "the volume gives the file no ID that tells it from one put in its place, so whether the file there is the one written is not known; keep the store on a local disk whose files keep their own IDs"},
	}
}

// replaceRefused is go-files' refusal err of a Replace of path, in the
// store's words, or nil when err is none it names.
func replaceRefused(path string, err error) error {
	for _, r := range replaceRefusals() {
		if errors.Is(err, r.is) {
			return fmt.Errorf("replace %s: %s: %w", path, r.why, err)
		}
	}
	return nil
}

// options are FileIn's for a file of the store: the old file's mode, or a
// shared file's for a new one (go-files' Shared: 0644 on Unix, its folder's
// inherited access list on Windows), and the old file's owner and group, so a
// group a repository shares stays its group (go-files' KeepOwner). On Windows
// go-files keeps an owner that is the writer's own and refuses any other with
// ErrNoOwner, as a new file there is always its writer's.
func options() []write.Option {
	return []write.Option{write.KeepMode(), write.Shared(), write.KeepOwner()}
}

// Remove takes away the regular file at path in root, so a roll-back undoes
// a file its run made, and flushes the folder that held it so the removal
// survives a power cut. A file that is not there is no error. A link, a
// folder or anything that is not a file is refused and stays. The path is
// walked with no link followed, so a link to .git as a folder on the path
// never carries a removal into it, and the removal is made in
// the file's folder opened by handle, never by the path again. The folder
// stays, as Replace made it. The check and the removal are two calls, so an
// empty folder put at path between them would go; the root lock keeps
// gragas's own runs out of that gap. A root another account owns is refused
// before anything, as port.ErrNotOwner, as Replace refuses it.
func (w Writer) Remove(root model.Root, path string) (err error) {
	s, name, err := w.at(root, path)
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	if err := mine("the root", s.root, w.as); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	old, err := s.walk("remove", path, name)
	switch {
	case err != nil:
		return err
	case old == nil:
		return nil
	case !old.Mode().IsRegular():
		return fmt.Errorf("remove %s: it is a %s, and only a file is removed", path, kindOf(old.Mode()))
	}
	dir, base, err := s.folderOf("remove", path, name)
	if err != nil {
		return err
	}
	defer func() { err = errClosed(err, dir.Close()) }()
	if err := confine.Remove(dir, base); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s.fail("remove", path, name, err)
	}
	if err := write.SyncFolder(dir, "."); err != nil {
		return fmt.Errorf("remove %s: the file is gone, but its folder could not be flushed, so a power cut now could bring it back: %w", path, err)
	}
	return nil
}

// LetGo is the Tree's (Tree.LetGo): the roots a Writer writes under are the
// ones its Tree holds open.
func (w Writer) LetGo(dir string) error { return w.Tree.LetGo(dir) }

// at is the store and the name inside it for a file's path. The root itself
// is no file.
func (w Writer) at(root model.Root, path string) (*store, string, error) {
	if path == "" {
		return nil, "", errors.New("a file is named by a path, and the empty path is the root")
	}
	// No writer writes a name a disk reads as another, .git among them: by name
	// on each component, as go-files' confine.Portable judges it, so .GIT, its
	// short name, the code points a disk ignores, a reserved name and a trailing
	// dot or space are refused alike. The
	// plan's vet and the roll-back refuse it too; this is the last place, for
	// whatever way another record reaches a write.
	s, name, err := w.Tree.at(root, path)
	if err != nil {
		return nil, "", err
	}
	// name is in the system's form (confine.Local), `sub\f` on Windows, so it is
	// split in the slash form: a \ inside a part is still refused as Portable
	// refuses it on Unix, and a separator is not.
	for seg := range strings.SplitSeq(filepath.ToSlash(name), "/") {
		if _, err := confine.Portable(seg); err != nil {
			return nil, "", fmt.Errorf("%s: %w", path, err)
		}
	}
	return s, name, nil
}

// parent makes each folder above name that is missing through go-files'
// confine.MkdirShared (gate/shared.json), a folder other accounts reach: on
// Unix confine.Mkdir at 0755 whatever the umask, with the folder that holds
// each new one flushed, so a file put in it is not lost with its folder
// (store.seams.3).
//
// Nothing goes by the path twice: Mkdir makes each folder in the
// handle of the one above it and opens it with no link followed, and refuses
// a link, anything that is not a folder, another account's folder or one that
// holds anything, swapped in on the way, as confine.ErrOutside, which matches
// port.ErrOutside here. The one swap it cannot tell, an empty folder of this
// account's renamed in, is go-files' to answer. On Windows each folder it makes
// inherits the access list of the folder above, and one that does not, or a
// folder above with no inheritable entry, is refused as confine.ErrOutside;
// nothing there is flushed.
func (s *store) parent(name string) error {
	dir := filepath.Dir(name)
	if dir == "." {
		return nil
	}
	made, err := confine.MkdirShared(s.root, dir)
	if err != nil {
		return fmt.Errorf("confine mkdir shared: %w", err)
	}
	if err := made.Close(); err != nil {
		return fmt.Errorf("close root: %w", err)
	}
	return nil
}

// folderOf opens the folder that holds name as a root of its own, once a
// walk with no link followed reaches it, and holds it to be the very folder
// walked: one swapped in between is refused as outside, and once it is open
// no swap on the way to it is followed, since nothing is reached by the path
// again. It answers the folder and name's last component.
func (s *store) folderOf(op, path, name string) (*os.Root, string, error) {
	dir, base := filepath.Dir(name), filepath.Base(name)
	walked, err := s.walk(op, path, dir)
	switch {
	case err != nil:
		return nil, "", err
	case walked == nil:
		return nil, "", s.fail(op, path, name, &fs.PathError{Op: op, Path: path, Err: fs.ErrNotExist})
	}
	folder, err := s.root.OpenRoot(dir)
	if err != nil {
		return nil, "", s.fail(op, path, name, err)
	}
	got, err := folder.Stat(".")
	if err == nil && !os.SameFile(got, walked) {
		err = fmt.Errorf("%s %s: its folder changed between the walk and the open, and nothing was done to it: %w", op, path, port.ErrOutside)
	}
	if err != nil {
		return nil, "", errors.Join(err, folder.Close())
	}
	return folder, base, nil
}

// mine refuses the folder dir, opened as a root, when an account other than
// this run's owns it, and names both, as what (the root, the state folder):
// the owner of the folder a write or a lock is made in could swap a name
// there. The owner is read by go-files' trust.OwnerOf
// on the folder opened, never by its path, and the account by its
// trust.Account, both in its form: "uid:N" on Unix, the SID on
// Windows, so a folder there that Administrators own is another account's
// and refused. as is a test's
// account, set through export_test.go. An account or an owner that cannot be
// read is refused too: nothing then says the folder is this run's.
func mine(what string, dir *os.Root, as func() string) error {
	me, err := account(as)
	if err != nil {
		return fmt.Errorf("%s %s: %w, so its owner cannot be compared and nothing is written: %w", what, dir.Name(), err, port.ErrNotOwner)
	}
	f, err := dir.Open(".")
	if err != nil {
		return fmt.Errorf("root open: %w", err)
	}
	owner, err := trust.OwnerOf(f)
	err = errClosed(err, f.Close())
	switch {
	case err != nil:
		return fmt.Errorf("%s %s: its owner cannot be read (%w), so nothing is written: %w", what, dir.Name(), err, port.ErrNotOwner)
	case owner == me:
		return nil
	}
	return fmt.Errorf("%s %s is owned by account %s, and this run is account %s: its owner could swap a name in it, so nothing is written: %w",
		what, dir.Name(), owner, me, port.ErrNotOwner)
}

// account is the account this process runs as, in go-files' trust form, or
// the one a test of this package set through export_test.go. One go-files
// cannot read, or reads beside an error, is an error: it fails closed.
func account(set func() string) (string, error) {
	if set != nil {
		return set(), nil
	}
	me, err := trust.Account()
	switch {
	case err != nil:
		return "", fmt.Errorf("this run's account cannot be read: %w", err)
	case me == "":
		return "", errors.New("this run's account cannot be read")
	}
	return me, nil
}

// writeNote writes the note of a lock this process has just taken, at name
// in state, through go-files' write.FileIn: a temp file in state and a rename
// there, at 0600 as go-files makes the lock file, so a link at the name is
// replaced and its target untouched, and a folder swapped on the way to state
// takes nothing. It says what go-files' Note writes and
// lock.Holder reads, the process and since when, one JSON line; Lock's take
// reads it back through lock.Holder, so a note go-files could not read is a
// refusal, never a lock held with no note. It is here, beside Replace, as
// this package's writes through write.FileIn are (arch.layers.2).
func writeNote(state *os.Root, name string, since time.Time) error {
	raw, err := json.Marshal(struct {
		PID   int       `json:"pid"`
		Since time.Time `json:"since"`
	}{os.Getpid(), since})
	if err != nil {
		return fmt.Errorf("json marshal: %w", err)
	}
	if err := write.FileIn(state, name, append(raw, '\n')); err != nil {
		return fmt.Errorf("write file in: %w", err)
	}
	return nil
}
