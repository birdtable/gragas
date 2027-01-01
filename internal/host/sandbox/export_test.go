package sandbox

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/birdtable/gragas/internal/model"
)

// Abandon leaves the folder sc as a run that stopped leaves it: the folder
// and all it holds stay, beside a lock file nobody holds. Folder.Remove is the
// only call that lets a lock go, and it removes the folder, so the folder is
// moved aside while it runs, and the lock file is made again. A folder s does
// not hold is left as it is.
func Abandon(s *Sandbox, sc model.Scratch) error {
	f := s.let(path.Base(sc.Dir))
	if f == nil {
		return nil
	}
	dir := filepath.FromSlash(sc.Dir)
	aside := filepath.Join(filepath.Dir(dir), "aside-"+f.Name())
	return errors.Join(os.Rename(dir, aside), f.Remove(), os.Rename(aside, dir), os.WriteFile(dir+".lock", nil, 0o600))
}

// Judge is judge, for the owner a test cannot plant without root.
func Judge(path, owner, me string) error { return judge(path, owner, me) }

// Owned is owned, for a description of a folder the test hands it.
func Owned(path string, fi fs.FileInfo, mounts []string) error { return owned(path, fi, mounts) }

// Unheld is unheld, for a refusal of trust.Held a test cannot plant without
// mounting a disk.
func Unheld(path string, err error) error { return unheld(path, err) }

// Untrusted is untrusted, for a refusal of the walk a test cannot plant
// without mounting a disk.
func Untrusted(dir string, err error) error { return untrusted(dir, err) }

// Met is met, for the block's EPERM and EACCES, which a test cannot plant
// without the block or an account that is refused a file.
func Met(err error) string { return met(err) }

// SystemName is systemName, which says what the system calls a folder.
func SystemName(real string) (string, error) { return systemName(real) }
