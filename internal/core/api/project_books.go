package coreapi

// The rulebooks a project holds, each with its own version, source, fingerprint
// and lock. What reads a pinned project's plugins goes over them all and never
// asks for the pin's one rulebook.

import (
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// heldBook is one rulebook a project holds.
type heldBook struct {
	// pin is its release as a copy of it is found and held.
	pin pinned
	// lock is what the project recorded of that release, nil where it has no
	// lock yet.
	lock *model.LockRecord
}

// heldBooks is the rulebooks the project l holds, said through say. A pin names
// one rulebook, so it is one entry; this function alone says so.
func heldBooks(l project.Loaded, say func(string) string) []heldBook {
	return []heldBook{bookOf(lockedPin(l, say), l.Records.Lock)}
}

// bookOf is the rulebook pin holds, with what the project recorded of it.
func bookOf(pin pinned, recorded *model.LockRecord) heldBook {
	return heldBook{pin: pin, lock: recorded}
}

// rows are the plugins of the release, as the lock names them.
func (h heldBook) rows() []model.LockPlugin {
	if h.lock == nil {
		return nil
	}
	return h.lock.Plugins
}

// release is the rulebook and the version the project holds of it, by its lock,
// and by its pin where it has no lock yet.
func (h heldBook) release() (rulebook, version string) {
	if h.lock != nil {
		return h.lock.Release, h.lock.Version
	}
	return h.pin.rulebook, h.pin.version
}

// releasesSaid names the release of each of books, through say.
func releasesSaid(books []heldBook, say func(string) string) string {
	out := make([]string, 0, len(books))
	for _, h := range books {
		rulebook, version := h.release()
		out = append(out, "release "+say(version)+" of "+say(rulebook))
	}
	return strings.Join(out, " and ")
}
