package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldToLock is the check AtLock makes of the cached copy of the lock's
// release: each file the lock holds a digest for is read from the copy and
// held to it. A file edited, removed or replaced on the disk after the release
// was fetched, or a copy fetched again after the tag moved, is refused, and is
// never read as the release the lock names. A file the lock does not name is
// not looked for: the lock holds the release's files, one digest each. A file
// with a second name, by a hard link, is read as any other: its bytes are held
// to the digest at this read, whichever name they were written through.
// sum is the walk already made of the copy, or the zero value: a file it gives
// a digest is held to the lock by that digest and is not read here, since what
// uses the file holds its bytes to the same one.
func heldToLock(tree port.Tree, lock *model.LockRecord) func(model.Root, model.TreeSum) error {
	return func(book model.Root, sum model.TreeSum) error {
		if lock == nil {
			return nil
		}
		for _, f := range lock.First().Files {
			got, walked := walkedDigest(tree, book, sum, f.Path)
			if !walked {
				data, err := tree.ReadWithin(book, f.Path, release.MaxFile, port.AnyName)
				if err != nil {
					return unreadCopy(f.Path, err)
				}
				got = digest.Prefixed(data)
			}
			if got != f.Digest {
				return fmt.Errorf("the copy's %s has the digest %s, and the lock holds %s: the copy changed after it was fetched, or the lock names another release", copyPath(f.Path), got, f.Digest)
			}
		}
		return nil
	}
}

// copyPath is the path at, one of the lock's or a finding's place, as it is
// said: hidden whole where it holds a login.
func copyPath(at string) string {
	if saysLogin(at) {
		return loginNotShown
	}
	return at
}

// unreadCopy is err, why the copy's file at was not read. Its words quote the
// path again, so they are left out where the path is not shown, and errors.Is
// still sees err.
func unreadCopy(at string, err error) error {
	if said := copyPath(at); said != at {
		return &maskedError{err: err, text: "read the copy's " + said + ": the reason is not shown, since it would repeat the path"}
	}
	return fmt.Errorf("read the copy's %s: %w", at, err)
}

// walkedDigest is the prefixed digest sum gives the file at of the copy book,
// and whether it gives one. A file over the bound a release's file is read to,
// or one the tree does not answer for, has none here, so the read that follows
// refuses it in its own words.
func walkedDigest(tree port.Tree, book model.Root, sum model.TreeSum, at string) (string, bool) {
	hex, ok := sum.Files[at]
	if !ok {
		return "", false
	}
	e, err := tree.Stat(book, at)
	if err != nil || e.Dir || e.Special || e.Size > release.MaxFile {
		return "", false
	}
	return digest.Prefix + hex, true
}
