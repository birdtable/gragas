package project

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Rulebooks are the releases a project at root is held to, each with the
// fingerprint the project has recorded for it and the place the project has it
// installed at: today the one release pin names, and none for a pin of a
// folder. Both are the lock's word, taken only from a lock of the pin's own
// rulebook: the fingerprint where the lock holds the pin's version, and the
// place, which says where to look and nothing of what is there. Every reader of
// a project's release goes over this list, and none makes an entry of its own.
func Rulebooks(root model.Root, pin model.Pin, lock *model.LockRecord) []model.ProjectRelease {
	if pin.Version == "" {
		return nil
	}
	at := model.ProjectRelease{Root: root, Rulebook: pin.Rulebook, Source: pin.Source, Version: pin.Version}
	if lock != nil && lock.First().Release == pin.Rulebook {
		at.Package = lock.First().Package
		if lock.ReleaseVersion() == pin.Version {
			at.Fingerprint = lock.First().Fingerprint
		}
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
