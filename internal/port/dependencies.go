package port

import "github.com/birdtable/gragas/internal/model"

// Dependencies reads the dependencies a root's project names in its
// manifests. It is the one place a manifest of another tool is read: the core
// holds no parser of go.mod or package.json, and an adapter answers for each
// ecosystem it has a reader for, one adapter per ecosystem, the way platform
// answers the reading of it (arch.ports.5).
type Dependencies interface {
	// Read answers the dependencies of the project at root, one row for each
	// dependency of each manifest the adapter reads, the manifests in the
	// order of their ecosystem's name and the rows of one manifest in the
	// order its file gives them or, where a file has no order, by name. A
	// dependency is a row once for each manifest that names it. A root with no
	// manifest the adapter reads has no rows, a nil list and no error. A
	// manifest that cannot be read whole, for it is not what its name says or
	// is too large to read, is an error that names the file; it is never
	// skipped, and no rows come with it. The rows are the caller's to change.
	Read(root model.Root) ([]model.Dependency, error)
}
