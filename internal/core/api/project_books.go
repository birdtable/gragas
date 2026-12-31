package coreapi

// The rulebooks a project holds, each with its own version, source, fingerprint
// and lock. What reads a pinned project's plugins goes over them all and never
// asks for the pin's one rulebook.

import (
	"slices"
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

// heldBooks is the rulebooks the project l holds, one for each the pin lists,
// said through say.
func heldBooks(l project.Loaded, say func(string) string) []heldBook {
	var out []heldBook
	for i := range l.Pin.Entries() {
		view := l.Of(i)
		lock := view.Records.Lock
		if lock != nil && i > 0 && len(lock.Rulebooks) == 0 {
			lock = nil
		}
		out = append(out, bookOf(lockedPin(view, say), lock))
	}
	return out
}

// lockPlugins are the plugins of every release lock holds, each once: two
// releases that ship one plugin ship the same files, or are refused.
func lockPlugins(lock model.LockRecord) []model.LockPlugin {
	if len(lock.Rulebooks) < 2 {
		return lock.First().Plugins
	}
	var out []model.LockPlugin
	for _, r := range lock.Rulebooks {
		out = appendNewPlugins(out, r.Plugins)
	}
	return out
}

// appendNewPlugins is out with each of rows that it does not hold.
func appendNewPlugins(out, rows []model.LockPlugin) []model.LockPlugin {
	for _, row := range rows {
		if !slices.Contains(out, row) {
			out = append(out, row)
		}
	}
	return out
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
	return h.lock.First().Plugins
}

// release is the rulebook and the version the project holds of it, by its lock,
// and by its pin where it has no lock yet.
func (h heldBook) release() (rulebook, version string) {
	if h.lock != nil {
		return h.lock.First().Release, h.lock.First().Version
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
