package project

// Detection of a project's kinds from its files (S67): init asks only what
// the files cannot tell, so a kind the files show is offered already ticked.
// A signal is a file or a folder a kind is read from. The kind is the slug the
// project's pin would name; the rulebook decides what it means.

import (
	"errors"
	"io/fs"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A Signal is one file or folder that shows a kind.
type Signal struct {
	// Path is where it is, slash-separated, relative to the project.
	Path string
	// Dir is true when the signal is a folder.
	Dir bool
	// Kind is the kind it shows.
	Kind string
}

// Signals are the signals init reads, in the order the kinds are offered.
func Signals() []Signal {
	return []Signal{
		{Path: "go.mod", Kind: "go"},
		{Path: "package.json", Kind: "node"},
		{Path: "migrations", Dir: true, Kind: "database"},
		{Path: "infrastructure", Dir: true, Kind: "infrastructure"},
	}
}

// DetectKinds answers the kinds the files of root show, in the order of
// Signals and none twice. A signal that is not there is no kind; a path of the
// wrong shape (a file where a folder is expected) is no kind either. A read
// that fails for any other reason is an error.
func DetectKinds(t port.Tree, root model.Root) ([]string, error) {
	var kinds []string
	seen := map[string]bool{}
	for _, s := range Signals() {
		e, err := t.Stat(root, s.Path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err //nolint:wrapcheck // the port's own error names the path
		}
		if e.Dir != s.Dir || seen[s.Kind] {
			continue
		}
		seen[s.Kind] = true
		kinds = append(kinds, s.Kind)
	}
	return kinds, nil
}
