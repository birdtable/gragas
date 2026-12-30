package model

// DependencyManifest is what one manifest says of itself and of what it requires: the name it gives its own project,
// "" where it gives none or one that no manifest can require, and a row for each requirement, by name.
type DependencyManifest struct {
	Name      string
	Ecosystem Ecosystem
	Requires  []Requirement
}

// Requirement is one name a manifest requires. A place it comes from that is no registry is said by its kind alone: the
// text of a path or an address may hold a private name or a login, and is in no field.
type Requirement struct {
	// Name is the name as the manifest spells it, for npm the name the project imports it by.
	Name string
	// InPlace is the name that is fetched in its stead: the module of a replace that applies to the version, or the
	// package an npm alias stands for. It is "" where Name itself is fetched.
	InPlace string
	// Version is the version a go.mod requires, before any replace, and "" for every other ecosystem.
	Version string
	// Replaced is whether a go.mod's replace applies to the version, by the module's own name too.
	Replaced bool
	// Indirect is whether a go.mod says that the project's own code does not import it.
	Indirect bool
	From     RequirementSource
}

// RequirementSource is where a requirement is fetched from.
type RequirementSource string

// The closed list of sources.
const (
	FromRegistry  RequirementSource = "registry"
	FromFolder    RequirementSource = "folder"
	FromWorkspace RequirementSource = "workspace"
	// FromAddress is a URL, a git reference, and every other spec with a colon or a slash that is none of the above, such
	// as a package of the registry with a patch on it.
	FromAddress RequirementSource = "address"
)

// ManifestNotRead is Dependencies.Requires refusing a manifest. Why is the adapter's own words and holds none of the
// file's text, and the error says no more than these two fields.
type ManifestNotRead struct {
	Path, Why string
}

func (e *ManifestNotRead) Error() string { return e.Path + ": " + e.Why }
