package coreapi

// aboveConfig is set for the read of a config below the project's folder whose
// tool extends files and loads no code. The scratch folder then has the
// project's shape, so a step's glob is a path of the project.
type aboveConfig struct {
	tool     string   // the tool, whose folder in .gragas/presets holds its built files
	exts     []string // the extensions of the manifest's config names, in lower case
	isolated bool     // the run is at the isolated level
	// locked is the digest the lock holds for each placed file, by its path.
	locked func() (map[string]string, error)
}
