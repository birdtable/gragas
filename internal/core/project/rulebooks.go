package project

import (
	"errors"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Rulebooks are the releases a project at root is held to, each with the
// fingerprint the project has recorded for it and the place the project has it
// installed at: today the one release pin names, and none for a pin of a
// folder. The place is the lock's word, taken only from a lock of the pin's own
// rulebook; it says where to look and nothing of what is there. Every reader of
// a project's release goes over this list, and none makes an entry of its own.
func Rulebooks(root model.Root, pin model.Pin, lock *model.LockRecord) []model.ProjectRelease {
	if pin.Version == "" {
		return nil
	}
	at := model.ProjectRelease{Root: root, Rulebook: pin.Rulebook, Source: pin.Source, Version: pin.Version, Fingerprint: pin.ContentHash}
	if lock != nil && lock.Release == pin.Rulebook {
		at.Package = lock.Package
	}
	return []model.ProjectRelease{at}
}

// mediumFor is the medium the release pin names is looked for through: the one
// rd makes for the project's entry, or rd's own where rd makes none.
func mediumFor(rd port.Readers, root model.Root, pin model.Pin, lock *model.LockRecord) port.Medium {
	if rd.For == nil {
		return rd.Medium
	}
	for _, at := range Rulebooks(root, pin, lock) {
		if at.Rulebook == pin.Rulebook {
			if m := rd.For(at); m != nil {
				return m
			}
		}
	}
	return rd.Medium
}

// lockPlaced is the lock in folder, read for the place it names: nil for a
// project with no lock, and for a reader that looks at no installed package. A
// lock that is refused names no place, and its refusal is the caller's to say
// where no copy of the release is found without it.
func lockPlaced(tree port.Tree, rd port.Readers, root model.Root, folder string) (*model.LockRecord, error) {
	if rd.For == nil {
		return nil, nil
	}
	file := path.Join(folder, LockPath)
	data, err := tree.Read(root, file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, &FileError{finding(file, 0, "cannot be read: %v", err)}
	}
	lock, err := ReadLockRecord(file, data)
	if err != nil {
		return nil, err
	}
	return &lock, nil
}
