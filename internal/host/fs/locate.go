package fs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/birdtable/go-files/confine"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Locate opens the nearest folder at or above start that holds marker. The
// walk is go-files' confine.Nearest up to the volume's top. A file where the
// walk needs a folder, the start itself or a folder of the marker's path, ends
// it on Nearest's error, which is never fs.ErrNotExist, on every system.
// Nearest asks each folder with Lstat, so a marker that is a link to nothing
// counts to it and not to Locate: os.Stat asks again in the folder found, and
// the walk goes on above such a marker (one os.Stat cannot follow for any
// other cause ends the walk on that error).
func (t *Tree) Locate(start, marker string) (model.Root, error) {
	if _, err := local(marker); err != nil || marker == "" {
		return "", fmt.Errorf("locate %q: a marker is a path inside the folder: %w", marker, port.ErrOutside)
	}
	from, err := filepath.Abs(start)
	if err != nil {
		return "", fmt.Errorf("locate %s: %w", marker, err)
	}
	for {
		dir, err := confine.Nearest(from, marker, "")
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("locate %s from %s: %w", marker, start, fs.ErrNotExist)
		}
		if err != nil {
			return "", fmt.Errorf("locate %s: %w", marker, err)
		}
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			return t.Open(dir)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("locate %s: %w", marker, err)
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", fmt.Errorf("locate %s from %s: %w", marker, start, fs.ErrNotExist)
		}
		from = up
	}
}
