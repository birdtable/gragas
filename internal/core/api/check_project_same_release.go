package coreapi

import (
	"bytes"
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// sameReleaseAtBase says whether the project l names its release as the merge
// base does: its pin the same rulebook, source and version, and its
// lock the same in every member but the files written into the project, which
// honest work changes. l is as LoadPin answers it, with the pin of the pin's
// own file, and the lock is read beside it: what is compared is what the run
// uses, not what HEAD holds.
//
// It is false wherever that is not known: an l that a load has opened, whose
// pin can be the lock's and not the file's; no merge base, or more than one; one
// that is HEAD, where the files would be compared with themselves; and a pin or
// a lock that either side lacks, that is a link at the base, or that cannot be
// read. True says that the base branch took this release, and never that the
// source has it.
func sameReleaseAtBase(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) bool {
	if l.Rulebook != "" || l.Bumped != "" {
		return false
	}
	h, base, why := mergeBase(ctx, l, ask)
	if why != "" {
		return false
	}
	if head, err := h.Base(ctx, l.Root, "HEAD", "HEAD"); err != nil || head == base {
		return false
	}
	was, err := h.Blob(ctx, l.Root, base, l.PinPath)
	if err != nil {
		return false
	}
	pin, err := project.ParsePin(p.FileNames, l.PinPath, was)
	if err != nil || pin.Version == "" || !slices.Equal(releasesNamed(pin), releasesNamed(l.Pin)) {
		return false
	}
	file := path.Join(l.Folder, project.LockPath)
	if was, err = h.Blob(ctx, l.Root, base, file); err != nil {
		return false
	}
	now, err := p.Tree.Read(l.Root, file)
	if err != nil {
		return false
	}
	before, read := lockedRelease(file, was)
	after, readNow := lockedRelease(file, now)
	return read && readNow && bytes.Equal(before, after)
}

// pinRelease is what an entry of a pin says of the release it names.
type pinRelease struct{ rulebook, source, version string }

// releasesNamed is what each entry of pin says of its release, in its order.
func releasesNamed(pin model.Pin) []pinRelease {
	var out []pinRelease
	for _, e := range pin.Entries() {
		out = append(out, pinRelease{e.Rulebook, e.Source, e.Version})
	}
	return out
}

// lockedRelease is the lock data, of file, as the lock's own bytes without the
// files written into the project: a member a later lock gains is compared too.
// It is false for a lock that is refused.
func lockedRelease(file string, data []byte) ([]byte, bool) {
	lock, err := project.ReadLockRecord(file, data)
	if err != nil {
		return nil, false
	}
	lock.Written = nil
	out, err := project.WriteLockRecord(lock)
	return out, err == nil
}
