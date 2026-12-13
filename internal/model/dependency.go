package model

// Dependency is one dependency a project's manifest names: the name and the
// version as the manifest writes them, and the ecosystem whose manifest it
// is. A version is the manifest's own text, a range included, and is never
// resolved.
type Dependency struct {
	// Name is the dependency as its manifest spells it, such as a module path.
	Name string
	// Version is the version or range as the manifest writes it.
	Version string
	// Ecosystem is the ecosystem of the manifest the row came from: Go for a
	// go.mod, Node for a package.json.
	Ecosystem Ecosystem
	// Replaced is whether the manifest replaces the dependency with another
	// source, so the build is not the version it names. Only a go.mod says so.
	Replaced bool
}
