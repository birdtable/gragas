package trust

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	gotrust "github.com/birdtable/go-files/trust"
	"github.com/birdtable/go-files/trust/trusttest"

	testenv "github.com/birdtable/go-testkit"
)

// TestTheOwnedReadJudgesTheFoldersAbove: ReadOwned judges
// every name on the way to the file, not the file alone, so an account that
// may write a folder on the way cannot have another file read at the name.
// Each of the four rows is refused,
// with nothing read, a refusal that matches go-files' ErrNotOwners and a fix
// that names the folder, of the reason FolderAbove: a file in
// a folder others can write; this
// account's other file put at the name by a hard link there; a missing file
// in such a folder; and a link on the way, in a folder of this account's,
// to a folder others can write that holds a file. The control, a file in a
// folder only this account writes, is read. A name on the way that is a
// file, not a folder, is NotRegular with no fix, as a pipe or a device on
// Windows is, not a folder another account can change. Risk:
// the names list, the settings file or the tools file is swapped by an
// account that writes a folder above it and read with no notice (A48,
// cli.config.12). Planted: the walk of the folders above taken out, so each
// row reads the substitute, or answers fs.ErrNotExist for the missing one;
// above's refusal with no reason (every row red, as Other); the walk's
// NotPlain left unset (the file-on-the-way row red, as FolderAbove).
func TestTheOwnedReadJudgesTheFoldersAbove(t *testing.T) {
	t.Parallel()
	// tempBase is a temporary folder of the test's own, named as the walk
	// names it: with the links on the way resolved, as a system's temporary
	// folder may hold one, and on Windows in its long form, not its 8.3 short
	// one. Each row builds below it, so the path it reads and the folder its
	// refusal names are the same spelling.
	tempBase := func(t *testing.T) string {
		t.Helper()
		base, err := filepath.EvalSymlinks(testenv.TempDir(t))
		if err != nil {
			t.Fatal(err)
		}
		return base
	}
	// folder makes a folder only this account may write, below a base of
	// the test's own, and lets others write it when open.
	folder := func(t *testing.T, base, name string, open bool) string {
		t.Helper()
		p := filepath.Join(base, name)
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if open {
			trusttest.Loosen(t, p, trusttest.OthersWrite)
		}
		return p
	}
	put := func(t *testing.T, p, text string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// refused wants the folder named as the row built it, below tempBase.
	refused := func(t *testing.T, data []byte, err error, dir string) {
		t.Helper()
		o, ok := errors.AsType[*Owned](err)
		switch {
		case !ok || data != nil:
			t.Fatalf("%q, %v; want nothing read, refused as *Owned", data, err)
		case !errors.Is(err, gotrust.ErrNotOwners) || errors.Is(err, fs.ErrNotExist):
			t.Errorf("%v; want it to match ErrNotOwners and not fs.ErrNotExist", err)
		case !strings.Contains(o.Why, "another account can change") || !strings.Contains(o.Why, dir):
			t.Errorf("why %q; want the folder %s named as one another account can change", o.Why, dir)
		case !strings.Contains(strings.Join(o.Fix, "\n"), dir):
			t.Errorf("fix %q; want a line that names the folder %s", o.Fix, dir)
		case o.Reason != FolderAbove:
			t.Errorf("reason %d; want FolderAbove (%d), so a reader that must not print the words says its own fix", o.Reason, FolderAbove)
		}
	}
	t.Run("a file in a folder only this account writes is read", func(t *testing.T) {
		t.Parallel()
		safe := folder(t, tempBase(t), "safe", false)
		put(t, filepath.Join(safe, "list"), "mine\n")
		if data, err := ReadOwned(filepath.Join(safe, "list"), nil); err != nil || string(data) != "mine\n" {
			t.Errorf("%q, %v; want it read", data, err)
		}
	})
	t.Run("a file in a folder others can write is refused", func(t *testing.T) {
		t.Parallel()
		open := folder(t, tempBase(t), "open", true)
		put(t, filepath.Join(open, "list"), "theirs\n")
		data, err := ReadOwned(filepath.Join(open, "list"), nil)
		refused(t, data, err, open)
	})
	t.Run("this account's other file put at the name by a hard link is refused", func(t *testing.T) {
		t.Parallel()
		base := tempBase(t)
		safe, open := folder(t, base, "safe", false), folder(t, base, "open", true)
		put(t, filepath.Join(safe, "other"), "theirs\n")
		if err := os.Link(filepath.Join(safe, "other"), filepath.Join(open, "list")); err != nil {
			t.Fatal(err)
		}
		data, err := ReadOwned(filepath.Join(open, "list"), nil)
		refused(t, data, err, open)
	})
	t.Run("a missing file in a folder others can write is refused, not missing", func(t *testing.T) {
		t.Parallel()
		open := folder(t, tempBase(t), "open", true)
		data, err := ReadOwned(filepath.Join(open, "list"), nil)
		refused(t, data, err, open)
	})
	t.Run("a link on the way to a folder others can write is refused", func(t *testing.T) {
		t.Parallel()
		base := tempBase(t)
		safe, open := folder(t, base, "safe", false), folder(t, base, "open", true)
		put(t, filepath.Join(open, "list"), "theirs\n")
		testenv.Link(t, open, filepath.Join(safe, "way"))
		data, err := ReadOwned(filepath.Join(safe, "way", "list"), nil)
		refused(t, data, err, open)
	})
	t.Run("a name on the way that is a file, not a folder, is refused as not a regular file, with no fix", func(t *testing.T) {
		t.Parallel()
		safe := folder(t, tempBase(t), "safe", false)
		put(t, filepath.Join(safe, "plain"), "mine\n")
		data, err := ReadOwned(filepath.Join(safe, "plain", "list"), nil)
		o, ok := errors.AsType[*Owned](err)
		switch {
		case !ok || data != nil:
			t.Fatalf("%q, %v; want nothing read, refused as *Owned", data, err)
		case !errors.Is(err, gotrust.ErrNotPlain) || errors.Is(err, gotrust.ErrNotOwners):
			t.Errorf("%v; want it to match ErrNotPlain and not ErrNotOwners", err)
		case o.Reason != NotRegular || len(o.Fix) != 0 || strings.Contains(o.Why, "another account"):
			t.Errorf("reason %d, why %q, fix %q; want NotRegular (%d), the kind named and no fix", o.Reason, o.Why, o.Fix, NotRegular)
		}
	})
}

// TestAWalkRefusalIsTheReadsRefusalOfTheSameCause: the walk's
// refusal of a folder above the file is the owned read's refusal of the same
// cause. A name whose writers the walk cannot judge (Unjudged: a disk whose
// owners go-files does not judge, or a volume that ignores ownership) is the
// disk's, OnMount with readMountFix, matching ErrMount, in words that say
// no other account can change it; a mount entry is MountEntry with
// readMountEntryFix; any other is FolderAbove with the walk's fix, or the
// line that makes the folder this account's. A name on the way that is no
// folder (NotPlain: on Windows a path that names a device or a pipe, or a
// file where a folder is) is NotRegular, matching ErrNotPlain and not
// ErrNotOwners, with no fix. A test cannot attach a disk that
// ignores ownership, so the walk's refusal is built here. Risk: every settings
// read on a home on a nosuid disk, or on a volume that ignores ownership, is
// said to be below a folder another account can change, with a fix that
// cannot work; a pipe named as the settings file is said to be below such a
// folder, with a fix that names the pipes' device. Planted: the Unjudged case
// taken out of aboveOwned (its row red, as FolderAbove); the NotPlain case
// taken out (its row red, as FolderAbove).
func TestAWalkRefusalIsTheReadsRefusalOfTheSameCause(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("base", "gragas")
	path := filepath.Join(dir, "settings.toml")
	for _, c := range []struct {
		name   string
		u      *Unsafe
		reason Reason
		fix    []string
		is     error
	}{
		{"a name on a disk whose owners are not judged", &Unsafe{Observed: "base is on the volume mounted on base, which ignores ownership", Fix: []string{MountFix}, Unjudged: true}, OnMount, []string{readMountFix}, gotrust.ErrMount},
		{"a mount entry", &Unsafe{Observed: "the mount disk, which is no mount's root", Fix: []string{MountEntryFix}, Entry: true}, MountEntry, []string{readMountEntryFix}, gotrust.ErrMountEntry},
		{"a folder others can write, with the walk's fix", &Unsafe{Observed: dir + " can be written by others", Fix: []string{"chmod o-w " + dir}}, FolderAbove, []string{"chmod o-w " + dir}, gotrust.ErrNotOwners},
		{"a folder others can write, with no fix", &Unsafe{Observed: dir + " can be written by others"}, FolderAbove, []string{"make " + dir + " this account's only, or move the file to a folder that is"}, gotrust.ErrNotOwners},
		{"a name on the way that is no folder", &Unsafe{Observed: dir + " names a device or a pipe, not a path on a drive or a volume", NotPlain: true}, NotRegular, nil, gotrust.ErrNotPlain},
	} {
		o := aboveOwned(path, dir, c.u)
		switch {
		case o.Reason != c.reason:
			t.Errorf("%s: reason %d; want %d", c.name, o.Reason, c.reason)
		case !slices.Equal(o.Fix, c.fix):
			t.Errorf("%s: fix %q; want %q", c.name, o.Fix, c.fix)
		case !errors.Is(o, c.is):
			t.Errorf("%s: %v; want it to match %v", c.name, o, c.is)
		case errors.Is(o, gotrust.ErrNotOwners) != (c.reason != NotRegular):
			t.Errorf("%s: %v; want it to match ErrNotOwners only where an account's writing is why", c.name, o)
		case !strings.Contains(o.Why, c.u.Observed):
			t.Errorf("%s: why %q; want the walk's words %q", c.name, o.Why, c.u.Observed)
		case (c.u.Unjudged || c.u.NotPlain) && strings.Contains(o.Why, "another account"):
			t.Errorf("%s: why %q; want the disk or the kind named, not another account", c.name, o.Why)
		}
	}
}
