package sandbox

import (
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/model"
)

// Abandon drops the lock of the folder sc as a run that stopped drops it:
// the lock is let go and its file and the folder stay, as they stay when the
// process that held them ends.
func Abandon(s *Sandbox, sc model.Scratch) error { return s.let(path.Base(sc.Dir)).Release() }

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
