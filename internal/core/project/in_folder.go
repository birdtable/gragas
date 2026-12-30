package project

// A rule's globs in a project that lies in a folder of its repository.

import (
	"slices"
	"strings"
)

// rootFolder is a folder that is read at the repository's root alone, as
// GitHub reads its workflows.
const rootFolder = ".github"

// FromTheRoot is whether glob is meant from the repository's root, in a project
// below it too.
func FromTheRoot(glob string) bool { return slices.Contains(strings.Split(glob, "/"), rootFolder) }

// PlainFolder is whether folder can be written in front of a glob as it is: no
// character of its name means anything there.
func PlainFolder(folder string) bool { return !strings.ContainsAny(folder, `*?[]{}\`) }

// InFolder is match for the globs of the rules of a project in folder, "" or
// "." for the repository's root. It takes a path from the repository's root,
// "" for the root, and counts the glob from the project's folder; a path
// outside that folder matches none. A glob meant from the repository's root
// (FromTheRoot) is matched against the whole path.
func InFolder(folder string, match Glob) Glob {
	if folder == "" || folder == "." {
		return match
	}
	return func(glob, at string) bool {
		if FromTheRoot(glob) {
			return match(glob, at)
		}
		if at == folder {
			return match(glob, "")
		}
		rest, in := strings.CutPrefix(at, folder+"/")
		return in && match(glob, rest)
	}
}
