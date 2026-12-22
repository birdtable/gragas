package trust

// The settings file and the tools file name the programs gragas runs, so
// each is read only when this account or root owns it and neither its group
// nor others can write it (cli.config.12). go-files' ReadOwned makes the
// check on the file itself, through the descriptor it reads, never on a path
// checked first and opened after, and never through a link at the name or
// on a pipe that would wait. Every folder on the way to the file is judged
// first, with Walk, so no account but this one or root can put another file
// at the name.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	gotrust "github.com/birdtable/go-files/trust"
)

// MaxOwned is the most a file ReadOwned reads may hold.
const MaxOwned = 1 << 20

// rootAccount is root as ReadOwned names an owner. On Windows no SID is
// "uid:0", so that read is refused as the first was, and the owner asked for
// after it, administrators, is Windows' root.
const rootAccount = "uid:0"

// administrators is the SID of Windows' Administrators group, which owns a
// file an administrator makes from an elevated shell, and every file of
// GitHub's elevated Windows runner. It is root's equal there, as go-files'
// walk already holds it, so ReadOwned reads its file once root's read is
// refused for its owner. No file of a Unix system is owned by a SID, so there
// the read is refused as root's was, and no system is told apart to ask it.
const administrators = "S-1-5-32-544"

// rootOwners are the owners ReadOwned asks for, in order, once the read for
// this account is refused for its owner alone: root, then Windows' root.
func rootOwners() []string { return []string{rootAccount, administrators} }

// Owned is what ReadOwned returns for a file it will not read: another
// account owns it, its group or others can write it, it is not a regular
// file, or it is larger than MaxOwned. It matches go-files' refusal, as
// trust.ErrNotOwners.
type Owned struct {
	// place and entry are MountsEntry's.
	place int
	entry string
	Path  string
	// Why says what is wrong, as the end of "the settings file <path> ...".
	Why string
	// Fix is the lines that fix it, one a step, none when there is none to type.
	Fix []string
	// Reason is which refusal it is, told by go-files' error and never by its
	// words, for a reader that must not print Why or Fix, which name the path.
	Reason Reason
	err    error
}

// Reason is which refusal of the owned read an Owned is.
type Reason int

const (
	// Other is a refusal of none of the reasons below: a file replaced at
	// each try of its check, or one refused for the kernel's overflow account.
	Other Reason = iota
	// ByOther is a file an account but this one or root owns.
	ByOther
	// Writable is a file its group or another account can write.
	Writable
	// IsLink is a link at the name, which is never followed.
	IsLink
	// NotRegular is a folder, a pipe or a device at the name.
	NotRegular
	// TooLong is a file over MaxOwned, refused whole.
	TooLong
	// OnMount is a file on a disk whose owners go-files does not judge: a
	// Linux mount it does not judge, or a macOS volume that ignores ownership.
	OnMount
	// MountEntry is a folder of the mounts handed in that go-files refuses as
	// an entry, before the file is opened.
	MountEntry
	// FolderAbove is a file below a name on its way that another account
	// can change: a folder its group or others can write, or a link to one,
	// judged by the walk before the file is opened, the file there or not.
	FolderAbove
)

// reasonOf is the Reason of go-files' refusal err of the file at path. A
// refusal that matches two is the narrower's: ErrMountEntry matches ErrMount,
// and ErrMount and ErrOwnersIgnored match ErrNotOwners.
func reasonOf(path string, err error) Reason {
	switch {
	case errors.Is(err, gotrust.ErrMountEntry):
		return MountEntry
	case errors.Is(err, gotrust.ErrMount), errors.Is(err, gotrust.ErrOwnersIgnored):
		return OnMount
	case errors.Is(err, gotrust.ErrNotOwners):
		return ByOther
	case errors.Is(err, gotrust.ErrOthersWrite):
		return Writable
	case errors.Is(err, gotrust.ErrNotPlain) && isLink(path):
		return IsLink
	case errors.Is(err, gotrust.ErrNotPlain):
		return NotRegular
	case errors.Is(err, gotrust.ErrTooLong):
		return TooLong
	}
	return Other
}

func (o *Owned) Error() string { return o.Path + " " + o.Why }

func (o *Owned) Unwrap() error { return o.err }

// MountsEntry is the place, from 1, of the refused entry among the mounts
// handed in, and why it is refused in words that hold no path; the reason is
// "" for a refusal that is no entry's, and the place 0 for an entry not told.
func (o *Owned) MountsEntry() (place int, reason string) { return o.place, o.entry }

// entryAt records that o is the refusal of the entry mount of mounts.
func (o *Owned) entryAt(mounts []string, mount, reason string) {
	o.place, o.entry = slices.Index(mounts, mount)+1, reason
}

// Refusal is what is wrong and the lines that fix it, one a step, which
// config's reader reads without importing this package.
func (o *Owned) Refusal() (why string, fix []string) { return o.Why, slices.Clone(o.Fix) }

// ReadOwned reads the whole file at path when this account owns it, or
// root does, or on Windows the Administrators group, and neither its group
// nor others can write it, and no folder on the way to it is one another
// account can change (above). A missing file is an error that matches
// fs.ErrNotExist. Root's is read only once this account's read is refused
// for its owner alone, and the Administrators group's only once root's is
// too; each read checks the descriptor it reads. mounts are GRAGAS_MOUNTS's
// folders, as config hands them, on whose disks a file mounted nosuid is
// judged by its owners in place of refused; go-files judges each as an entry
// before it opens the file, and a refused one is the file's refusal, naming
// the mount. In a test binary it asks with Who.Overflow
// first, as walk does, since in a user namespace the names above an entry
// are root's as the overflow account.
//
// On Windows go-files takes an entry for this account's own user SID as no
// other account's, so a file an elevated shell made in this account's
// profile, the Administrators group's with that entry inherited, is read.
// The cost: the same account unelevated may write that file too, so a read
// for the Administrators group does not show that only elevated code wrote
// it. Every caller needs only that no account but this one or root can
// write the file: the settings, tools and names files, the texts an audit
// is given, the index cache and the plugin approvals. A caller that needs
// elevated code alone to have written a file judges it with Held or Walk
// and Who.RootOnly instead.
func ReadOwned(path string, mounts []string) ([]byte, error) {
	me, err := gotrust.Account()
	if err != nil {
		return nil, fmt.Errorf("trust account: %w", err)
	}
	return readOwned(path, me, rootOwners(), mounts)
}

// readOwned is ReadOwned for the account me and then, while each read before
// is refused for its owner alone, each of roots in turn, which a test of this
// package names, so it sees another account's file refused and root's read
// with no second account. A read refused for anything but its owner ends the
// asking, and is the refusal; one refused for its owner alone leaves the
// first read's refusal the one said, since it names this account.
func readOwned(path, me string, roots []string, mounts []string) ([]byte, error) {
	if err := above(path, mounts); err != nil {
		return nil, err
	}
	data, err := read(path, me, mounts)
	for _, owner := range roots {
		if !errors.Is(err, gotrust.ErrNotOwners) || errors.Is(err, gotrust.ErrMount) {
			break
		}
		if owner == me {
			continue
		}
		var again error
		data, again = read(path, owner, mounts)
		if again == nil || !errors.Is(again, gotrust.ErrNotOwners) {
			err = again
		}
	}
	if err == nil {
		return data, nil
	}
	refused := owned(path, me, err)
	var u *gotrust.Unsafe
	if o, ok := errors.AsType[*Owned](refused); ok && errors.Is(err, gotrust.ErrMountEntry) && errors.As(err, &u) {
		o.entryAt(mounts, u.Path, entryReason(entryWords(u)))
	}
	return nil, refused
}

// above judges every name on the way to the file at path, the folder that
// holds it and each name above that, with Walk, as git's and the tools'
// programs are judged. go-files' ReadOwned judges the file
// alone, so an account that may write a folder on the way could move the
// file aside and put another file of this account's at the name, a hard link
// among them, or turn a link on the way to a folder that holds another. A
// folder the walk passes only this account or root can change, so the read
// after it reads what the walk judged. It fails closed: a folder another
// account can write is refused, the file there or not, with the walk's line
// that fixes that folder, or, where go-files gives none, the line that makes
// it this account's only. A name on the way that is no folder, on Windows a
// path that names a device or a pipe among them, is refused as not a regular
// file, before anything is opened. A missing folder is not
// there to be read, so it is answered as the read would answer it, matching
// fs.ErrNotExist; a name the walk cannot read is its *Failed.
func above(path string, mounts []string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return &Failed{What: "the folder of " + path + " could not be found", Err: err}
	}
	dir := filepath.Dir(abs)
	_, err = Walk(Subject{Name: "the folder", File: "the file", Last: Folder, Bare: true}, dir, Who{Mounts: mounts})
	u, ok := errors.AsType[*Unsafe](err)
	if !ok {
		return err
	}
	o := aboveOwned(path, dir, u)
	if u.Entry {
		o.entryAt(mounts, u.mount, u.reason)
	}
	return o
}

// aboveOwned is the walk's refusal u of the folder dir, on the way to the
// file at path, as the owned read's refusal, with the reason, words and fix
// the read itself would give the same cause.
func aboveOwned(path, dir string, u *Unsafe) *Owned {
	switch {
	case u.Entry:
		// A mount of the variable the walk refused as an entry: the mount is
		// why, in the words and with the fix the read gives it, since the
		// mounts setting is in the file this refuses.
		return &Owned{Path: path, Why: "is read with the mounts " + MountsVar + " names, and " + u.Observed, Fix: []string{readMountEntryFix}, Reason: MountEntry, err: errors.Join(gotrust.ErrMountEntry, u)}
	case u.Unjudged:
		// A name whose writers the walk cannot judge: a disk whose owners
		// go-files does not judge, or a volume that ignores ownership. The
		// disk is why, not another account, and the read gives it OnMount
		// and readMountFix, since the mounts setting is in the file this
		// refuses.
		return &Owned{Path: path, Why: "is below a name on a disk whose owners are not judged: " + u.Observed, Fix: []string{readMountFix}, Reason: OnMount, err: errors.Join(gotrust.ErrMount, u)}
	case u.NotPlain:
		// A name on the way that is no folder: on Windows a path that names
		// a device or a pipe, refused before anything is opened, so the read
		// never waits on it; or a file where a folder is. No account's
		// writing is why, so it is the read's NotRegular, matching
		// ErrNotPlain, with no fix: no line makes a pipe a file.
		return &Owned{Path: path, Why: "is below a name that is not a folder: " + u.Observed, Reason: NotRegular, err: errors.Join(gotrust.ErrNotPlain, u)}
	}
	fix := u.Fix
	if len(fix) == 0 {
		fix = []string{"make " + dir + " this account's only, or move the file to a folder that is"}
	}
	return &Owned{Path: path, Why: "is below a name another account can change: " + u.Observed, Fix: fix, Reason: FolderAbove, err: errors.Join(gotrust.ErrNotOwners, u)}
}

// read is go-files's ReadOwned of path for owner, with mounts as its
// Who.Mounts, asked with Who.Overflow first in a test binary, as walk asks
// Path; where go-files refuses that with ErrOverflow, as off Linux or in the
// first namespace, it is asked again without it. A program asks once.
func read(path, owner string, mounts []string) ([]byte, error) {
	if testing.Testing() {
		data, err := gotrust.ReadOwned(path, owner, false, MaxOwned, gotrust.Who{Overflow: true, Mounts: mounts})
		if !errors.Is(err, gotrust.ErrOverflow) {
			if err != nil {
				return data, fmt.Errorf("trust read owned: %w", err)
			}
			return data, nil
		}
	}
	data, err := gotrust.ReadOwned(path, owner, false, MaxOwned, gotrust.Who{Mounts: mounts})
	if err != nil {
		return nil, fmt.Errorf("trust read owned: %w", err)
	}
	return data, nil
}

// owned is go-files' refusal err of the file at path, read for the account
// me, in the words config puts after "the settings file <path>", with the
// line that fixes it. An error that is no refusal, a missing file among
// them, is answered as it is.
func owned(path, me string, err error) error {
	var u *gotrust.Unsafe
	if !errors.As(err, &u) || errors.Is(err, fs.ErrNotExist) {
		return err
	}
	o := &Owned{Path: path, Why: strings.TrimPrefix(u.Observed, path+" "), Fix: fixSteps(u.Fix), Reason: reasonOf(path, err), err: err}
	switch {
	case errors.Is(err, gotrust.ErrMountEntry):
		// go-files judged a folder of the variable before it opened the
		// file: the mount the person named is why, not the
		// file, so its words name the mount and the variable.
		o.Why, o.Fix = "is read with the mounts "+MountsVar+" names, and "+mountEntry(u).Observed, []string{readMountEntryFix}
	case errors.Is(err, gotrust.ErrMount):
		// ErrMount wraps ErrNotOwners, and no owner is why: the disk is. The
		// mounts setting is in the file this refuses, so only the variable
		// can let it be read.
		o.Fix = []string{readMountFix}
	case errors.Is(err, gotrust.ErrNotOwners):
		// go-files names only the owner it was asked for, this account.
		by, _, _ := strings.Cut(o.Why, ", not by ")
		o.Why, o.Fix = notMine(by, me), fixSteps(gotrust.Fix{Path: path, Owner: me})
	case errors.Is(err, gotrust.ErrNotPlain) && isLink(path):
		// go-files opened the name with no link followed; the name is told
		// apart from a pipe or a folder by its own entry, for the words only.
		o.Fix = []string{unlink}
	}
	return o
}

// notMine is why a file owned as by says, "is owned by uid:1001", is refused
// to the account me: neither this account nor root owns it, root being on
// Windows the Administrators group too, whose file is read. On Windows the
// words say the fix wants an elevated shell.
func notMine(by, me string) string {
	why := by + ", not by this account or root"
	if strings.HasPrefix(me, "S-1-") {
		why += "; only an elevated shell can give it to this account"
	}
	return why
}

// readMountFix is the fix of a settings or tools file on a disk whose
// owners go-files does not judge: the mounts setting is read from the
// settings file, so only GRAGAS_MOUNTS lets either be read.
const readMountFix = "when root mounted that disk for this machine, set " + MountsVar + " to the folder it is mounted on; the " + MountsKey + " setting is in the settings file, so it cannot let that file be read; else move the file to a disk whose owners are judged"

// readMountEntryFix is the fix of a mount in GRAGAS_MOUNTS that go-files
// refuses as an entry (ErrMountEntry), MountEntryFix for the variable alone.
const readMountEntryFix = "set " + MountsVar + " to the folder the disk is mounted on itself, as root made it, with no link on the way and no folder above it another account can write"

// unlink is the fix of a settings or tools file that is a link: gragas
// follows none, so only the file itself at the name is read.
const unlink = "replace the link with the file itself"

// isLink is whether the name path is a link itself.
func isLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().Type() == fs.ModeSymlink
}
