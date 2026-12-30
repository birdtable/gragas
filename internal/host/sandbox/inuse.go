package sandbox

// Each scratch folder is go-files' scratch folder: it holds a lock of its own
// for as long as it is in use, in a file beside it, taken before the folder is
// made. So a clear removes only a folder no run holds, and runs of two roots
// never wait on one another for the folder every root's scratch folders are
// made in. A folder with no lock file is never removed by a clear, as nothing
// says whether a run uses it.

import (
	"fmt"
	"os"
	"strings"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/scratch"
)

// tailDigits is how many lower-case hex digits follow the prefix in the name
// of a scratch folder.
const tailDigits = 16

// named says whether name is one a scratch folder has, the whole of it: the
// name of a folder's lock file starts with the folder's own and is none.
func named(name string) bool {
	digits, ours := strings.CutPrefix(name, prefix)
	return ours && len(digits) == tailDigits && strings.Trim(digits, "0123456789abcdef") == ""
}

// keep holds the scratch folder f until Release.
func (s *Sandbox) keep(f *scratch.Folder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.folders == nil {
		s.folders = map[string]*scratch.Folder{}
	}
	s.folders[f.Name()] = f
}

// let gives up the scratch folder name this adapter holds, and answers it,
// nil when it holds none.
func (s *Sandbox) let(name string) *scratch.Folder {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.folders[name]
	delete(s.folders, name)
	return f
}

// drop removes the scratch folder name this adapter holds, with its lock
// file, and answers false when it holds none.
func (s *Sandbox) drop(name string) (bool, error) {
	f := s.let(name)
	if f == nil {
		return false, nil
	}
	if err := f.Remove(); err != nil {
		return true, fmt.Errorf("remove: %w", err)
	}
	return true, nil
}

// remove removes the scratch folder name. One this adapter does not hold, as
// after a removal that failed, is removed below root, and its lock file is
// left to the next sweep.
func (s *Sandbox) remove(root *os.Root, name string) error {
	if held, err := s.drop(name); held {
		return err
	}
	if err := confine.RemoveAllOwned(root, name); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	return nil
}
