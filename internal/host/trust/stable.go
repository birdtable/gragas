package trust

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/appdirs"
	"github.com/birdtable/go-files/confine"
	gotrust "github.com/birdtable/go-files/trust"
)

// StableTemp makes the folder the cached members of the Taskfile hand Go's
// test cache as TMPDIR, at mode 0700, and returns it once its way from / down
// is trusted as the running account. go-files's
// appdirs.Temp makes and judges the account's own temp folder for gragas,
// <temp>/gragas-<uid> on Unix and <temp>\gragas on Windows, with no link in
// it, and the folder tmp is made in it, so the path is fixed for each user and
// the test cache sees one on every run. A folder a group can write, or below a
// parent one can, is refused as an *Unsafe, whose message the caller prints, so
// the refusal is the trust walk's and not red tests later. A temp folder that
// is, lies inside or holds one of apart (the work tree) is refused with an
// *Unsafe too. Each of apart is made absolute and must be there:
// one that is not is an *Unsafe, and an empty one is left out.
//
// It takes no configured mounts, unlike the folders below: its caller reads no
// config.
func StableTemp(apart []string) (string, error) {
	kept, err := workTrees(apart)
	if err != nil {
		return "", err
	}
	dir, err := accountTemp(homeApp, gotrust.Who{Apart: kept})
	if err != nil {
		return "", refusal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("open root: %w", err)
	}
	tmp, err := confine.Mkdir(root, "tmp", 0o700)
	if err != nil {
		return "", errors.Join(err, root.Close())
	}
	if err := errors.Join(tmp.Close(), root.Close()); err != nil {
		return "", err
	}
	return filepath.Join(dir, "tmp"), nil
}

// accountTemp is go-files's appdirs.Temp of app for who, asked as walk asks
// the trust walk: in a test binary first with appdirs.TempOverflow, which
// go-files grants only on Linux in a user namespace that maps this account and
// not root, where root's / shows as the overflow account's, and
// again with Temp where go-files refuses that with ErrOverflow.
// A program asks Temp once.
func accountTemp(app string, who gotrust.Who) (string, error) {
	if testing.Testing() {
		if dir, err := appdirs.TempOverflow(app, who); !errors.Is(err, gotrust.ErrOverflow) {
			if err != nil {
				return dir, fmt.Errorf("appdirs temp overflow: %w", err)
			}
			return dir, nil
		}
	}
	dir, err := appdirs.Temp(app, who)
	if err != nil {
		return "", fmt.Errorf("appdirs temp: %w", err)
	}
	return dir, nil
}

// workTrees is apart as appdirs.Temp takes it: no empty entry, each absolute
// and clean, and each checked to be there before anything is made.
func workTrees(apart []string) ([]string, error) {
	var out []string
	for _, a := range apart {
		if a == "" {
			continue
		}
		abs, err := filepath.Abs(a)
		if err != nil {
			return nil, fmt.Errorf("abs: %w", err)
		}
		if _, err := os.Stat(abs); err != nil {
			return nil, &Unsafe{Observed: "the work tree " + Quote(abs) + " cannot be checked: " + err.Error(), Fix: []string{"run in a folder that exists"}}
		}
		out = append(out, abs)
	}
	return out, nil
}

// temp names the temp folder for a person, the folder of a refusal.
func temp() Subject {
	return Subject{Name: "the temp folder", File: "the temp folder", Last: Folder, Bare: true}
}

// refusal is err of appdirs.Temp in the words of the temp folder: a temp
// folder that is, lies inside or holds the work tree as an *Unsafe that
// says so, whether go-files's walk refused it by Who.Apart (an *Unsafe
// matching ErrInside, which carries no fix of its own) or its last check
// did; go-files's other refusals of the walk as an *Unsafe
// with its fix line; and any other error as it is.
func refusal(err error) error {
	if errors.Is(err, gotrust.ErrInside) {
		return &Unsafe{Observed: "the temp folder is, or is inside, or holds, the work tree, where a head can commit a file the tools read: " + err.Error(),
			Fix: []string{"give the temp folder a folder outside the work tree"}}
	}
	if u, ok := errors.AsType[*gotrust.Unsafe](err); ok {
		return temp().unsafe("", u, err)
	}
	return err
}

// RunHome makes a Home of its own for one run in the account's own temp folder
// for gragas (appdirs.Temp, as StableTemp), a fresh folder at mode 0700
// (confine.MkdirFresh) beside the runs of any other, kept apart from the folders
// of apart, on whose disks mounts counts as accountRoot says. It answers the
// folder and the call that removes it and all it holds, which the caller makes
// when the run ends. The folder is by its real path, since appdirs.Temp answers
// the one above it with no link in it, and go-proc's block takes a read-write
// folder by that path alone.
func RunHome(apart, mounts []string) (dir string, remove func() error, err error) {
	parent, root, err := accountRoot(homeApp, apart, mounts)
	if err != nil {
		return "", nil, err
	}
	made, name, err := confine.MkdirFresh(root, homePrefix)
	if err != nil {
		return "", nil, errors.Join(err, root.Close())
	}
	if err := made.Close(); err != nil {
		return "", nil, errors.Join(err, root.Close())
	}
	// The Home is this account's own, and a program in it may have left a
	// folder read-only (0555), as the go command leaves a module cache:
	// go-files' confine.RemoveAllOwned gives each such folder its owner's
	// write bit before it empties it, and follows no link.
	return filepath.Join(parent, name), func() error {
		return errors.Join(confine.RemoveAllOwned(root, name), root.Close())
	}, nil
}

// homeApp is the app whose account temp folder holds the stable tmp and every
// Home, the folder SweepHomes reads; workApp is the app whose account temp
// folder holds every FreshFolder and its lock file, and nothing else. Neither
// is inside the other.
const (
	homeApp = "gragas"
	workApp = "gragas-work"
)

// homePrefix starts the name of every Home RunHome makes, and of no folder
// FreshFolder makes, so SweepHomes takes the one and never the other.
const homePrefix = "run-"

// accountRoot is the account's own temp folder for app, made and judged by the
// trust walk as accountTemp says, apart from the folders of apart, and that
// folder opened as a root, which the caller closes. mounts are config.Config's
// Mounts, on whose disks the walk accepts a name as Who.Mounts says; a caller
// with no config passes none.
func accountRoot(app string, apart, mounts []string) (parent string, root *os.Root, err error) {
	kept, err := workTrees(apart)
	if err != nil {
		return "", nil, err
	}
	parent, err = accountTemp(app, gotrust.Who{Apart: kept, Mounts: mounts})
	if err != nil {
		return "", nil, refusal(err)
	}
	root, err = os.OpenRoot(parent)
	if err != nil {
		return "", nil, fmt.Errorf("open root: %w", err)
	}
	return parent, root, nil
}

// entriesOf is every entry of the folder root is opened at.
func entriesOf(root *os.Root) ([]os.DirEntry, error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, fmt.Errorf("root open: %w", err)
	}
	entries, err := dir.ReadDir(-1)
	if err := errors.Join(err, dir.Close()); err != nil {
		return nil, err
	}
	return entries, nil
}

// removeTries is how often a sweep removes one Home before it says the Home
// stays.
const removeTries = 5

// sweepHome removes the Home name of root by remove, and takes it for gone only
// when look answers that the name is not there: a removal that meets another in
// the same Home can answer nil with the folder still there, its modification
// time new, so no sweep would take it again before it is old once more. A name
// that is there, or a look that cannot tell, is removed again, removeTries times
// in all. Then it is an error that names the Home, with what the last look or
// removal answered. The first removal's error is given back as it is; a later
// one may be the other sweep's doing, so the look decides.
func sweepHome(root *os.Root, name string, remove, look func(*os.Root, string) error) error {
	var last error
	for try := range removeTries {
		removed := remove(root, name)
		if removed != nil && try == 0 {
			return removed
		}
		looked := look(root, name)
		if errors.Is(looked, fs.ErrNotExist) {
			return nil
		}
		last = errors.Join(removed, looked)
	}
	stays := fmt.Errorf("it is still there after %d removals", removeTries)
	return &fs.PathError{Op: "remove", Path: filepath.Join(root.Name(), name), Err: errors.Join(stays, last)}
}

// lookAt is nil when name is there in root.
func lookAt(root *os.Root, name string) error {
	if _, err := root.Lstat(name); err != nil {
		return fmt.Errorf("root lstat: %w", err)
	}
	return nil
}

// SweepHomes removes every Home of RunHome that no live run can hold: each
// run-* folder in the account's temp folder not written in for older, the longest a step lives. A younger one is
// held, and left; so is any name RunHome could not have made. Every removal is
// made through the folder as a root, so no link is followed. Another sweep, in
// a second run of gragas, may remove the same old Home at the same time:
// go-files' confine.RemoveAllOwned counts a Home, or a name in it, that is
// going or gone as removed.
func SweepHomes(apart, mounts []string, older time.Duration) (err error) {
	_, root, err := accountRoot(homeApp, apart, mounts)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	entries, err := entriesOf(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, homePrefix) || !e.IsDir() {
			continue
		}
		if info, ierr := e.Info(); ierr != nil || time.Since(info.ModTime()) < older {
			continue
		}
		err = errors.Join(err, sweepHome(root, name, confine.RemoveAllOwned, lookAt))
	}
	return err
}
