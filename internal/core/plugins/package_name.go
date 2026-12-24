package plugins

// IsPackageName says whether name is a package's name, with a scope or none: it
// has no step that leads out of the folder it is looked for in.
func IsPackageName(name string) bool { return packageName.MatchString(name) }
