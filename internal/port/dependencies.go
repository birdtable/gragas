package port

import "github.com/birdtable/gragas/internal/model"

// Dependencies reads the dependencies a root's project names in its
// manifests. It is the one place a manifest of another tool is read: the core
// holds no parser of go.mod or package.json, and an adapter answers for each
// ecosystem it has a reader for, one adapter per ecosystem, the way platform
// answers the reading of it (arch.ports.5).
type Dependencies interface {
	// Read answers the dependencies the manifest at path names, slash-separated
	// and relative to root: one row for each, in the order its file gives
	// them or, where a file has no order, by name. An adapter reads a path
	// whose last part is its manifest's name, and answers no rows and no error
	// for any other, so an adapter for each ecosystem can be asked the one
	// path. A missing manifest has no rows, a nil list and no error. A path
	// that leaves the root matches ErrOutside, and a link on it is refused, as
	// Tree.Read refuses one. A manifest that cannot be read whole, for it is
	// not what its name says or is over the size an adapter reads to, is an
	// error that names the file; it is never skipped, and no rows come with
	// it. The rows are the caller's to change.
	Read(root model.Root, path string) ([]model.Dependency, error)
	// Module answers the module the manifest at path says it is, as an import
	// of its packages is written: "" and no error for a missing manifest, for
	// a path that is not the adapter's manifest, and for an ecosystem with no
	// such name. A manifest that must name one and names none is an error, as
	// is one Read refuses to read.
	Module(root model.Root, path string) (string, error)

	// Requires answers what the manifest of those bytes requires, whichever
	// tree or commit they are from: path is what it is called, and nothing at
	// it is opened. It is false, with no error, for a path that is no manifest
	// of the adapter's ecosystem. Every name Read answers for the same bytes
	// is a requirement's Name. A manifest that cannot be read whole, is over
	// the size Read takes, or requires what has not the form of a name in its
	// ecosystem, is an error and no manifest; its own name, where it has not
	// that form, is answered as none. The error is a
	// *model.ManifestNotRead that nothing wraps: it names the path and, where
	// there is one, the line, and never any text of the file, for that may
	// hold a private name or a login.
	Requires(path string, data []byte) (model.DependencyManifest, bool, error)
}
