package model

// ReleaseRequest is the request of release: where the folder is written,
// the folder of the release before it, and the owner's inputs the folder
// holds beside what gragas makes.
type ReleaseRequest struct {
	// Releases is the folder releases are written in; the release is written to
	// <Releases>/<version>/.
	Releases string
	// Previous is the folder the last release was written to, empty for a
	// first release.
	Previous string
	// Package is the path of the package file, held at the folder's root;
	// empty for none.
	Package string
	// Checkers is the folder of the built checkers, one folder for each, held
	// under checkers/<name>/; empty for none.
	Checkers string
	// GoAnalyzers is the folder of the Go analyzers' source, held under
	// checkers/go-analyzers/; empty for none.
	GoAnalyzers string
}
