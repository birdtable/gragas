package project

import (
	"errors"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Names are the names of a project's files beside the pin, each
// slash-separated and relative to the folder that holds .gragas/, as the
// caller's one path function makes them. An empty name is a file not read.
type Names struct {
	Lock, Waivers, Baselines, Checks, Layout, Owners, State string
	// Holds is where check writes how far the project holds its rules.
	Holds string
	// Manifest is a package's manifest, relative to the package's folder.
	Manifest string
}

// Records are the files a project keeps beside its pin that its team
// commits. A file that is not there is the zero value: no lock yet, no
// waivers, no baselines.
type Records struct {
	// Lock is nil when the project has none.
	Lock      *model.LockRecord
	Waivers   model.Waivers
	Baselines model.Baselines
	// Checks is nil when the project has no checks file.
	Checks *model.HeldChecks
	// Layout is nil when the project has no layout file.
	Layout *model.ProjectLayout
	// Owners is nil when the project has no owners file.
	Owners *model.ProjectOwners
}

// ReadRecords reads the lock, the waivers, the baselines, the checks, the
// layout and the owners beside l's pin.
// A file that is there and refused is its parser's *FileError or
// *NewerFile; one that cannot be read is a *FileError naming it.
func ReadRecords(tree port.Tree, l Loaded, names Names) (Records, error) {
	var out Records
	err := errors.Join(
		beside(tree, l, names.Lock, func(file string, data []byte) error {
			lock, err := ReadLockRecord(file, data)
			if err == nil {
				out.Lock = &lock
			}
			return err
		}),
		beside(tree, l, names.Waivers, func(file string, data []byte) (err error) {
			out.Waivers, err = ParseWaivers(file, data)
			return err
		}),
		beside(tree, l, names.Baselines, func(file string, data []byte) (err error) {
			out.Baselines, err = ParseBaselines(file, data)
			return err
		}),
		beside(tree, l, names.Checks, func(file string, data []byte) error {
			checks, err := ParseHeldChecks(file, data)
			if err == nil {
				out.Checks = &checks
			}
			return err
		}),
		besideWithin(tree, l, names.Layout, maxLayoutFile, func(file string, data []byte) error {
			layout, err := ParseLayout(file, data)
			if err == nil {
				out.Layout = &layout
			}
			return err
		}),
		besideWithin(tree, l, names.Owners, maxOwnerFile, func(file string, data []byte) error {
			owners, err := ParseOwners(file, data)
			if err == nil {
				out.Owners = &owners
			}
			return err
		}),
	)
	if err != nil {
		return Records{}, err
	}
	return out, nil
}

// beside reads the file name beside l's pin and hands it to parse, when it is
// named and there.
func beside(tree port.Tree, l Loaded, name string, parse func(file string, data []byte) error) error {
	return handed(l, name, func(file string) ([]byte, error) { return tree.Read(l.Root, file) }, parse)
}

// besideWithin is beside for a file of at most limit bytes.
func besideWithin(tree port.Tree, l Loaded, name string, limit int64, parse func(file string, data []byte) error) error {
	return handed(l, name, func(file string) ([]byte, error) { return tree.ReadWithin(l.Root, file, limit, port.AnyName) }, parse)
}

func handed(l Loaded, name string, read func(string) ([]byte, error), parse func(file string, data []byte) error) error {
	if name == "" {
		return nil
	}
	file := path.Join(l.Folder, name)
	data, err := read(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return &FileError{finding(file, 0, "cannot be read: %v", err)}
	}
	return parse(file, data)
}
