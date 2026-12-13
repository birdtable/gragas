package project

// Dependency is one dependency a project's manifest names: the name and
// version as the manifest writes them, and the ecosystem whose manifest it
// is. Only two ecosystems are read, and no other is guessed at.
type Dependency struct {
	Name      string
	Version   string
	Ecosystem string
}

// The ecosystems the readers know.
const (
	EcosystemGo  = "go"
	EcosystemNpm = "npm"
)

// maxManifest is the most bytes a manifest is read to; a larger file is a
// finding, not a read.
const maxManifest = 8 << 20
