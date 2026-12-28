package coreapi

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
)

// inProject says whether the project holds at, a skip's path: each step by the
// name its folder lists, as a skip matches a file (spec 16.6), so a name in
// another case is not there on any system. A folder that cannot be listed
// answers yes: nothing is known to be missing.
func inProject(repo fs.FS, at string) bool {
	dir := "."
	for name := range strings.SplitSeq(at, "/") {
		entries, err := fs.ReadDir(repo, dir)
		if errors.Is(err, fs.ErrNotExist) {
			return false
		}
		if err != nil {
			// a file has no names below it, on any system
			info, stat := fs.Stat(repo, dir)
			return stat != nil || info.IsDir()
		}
		if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name }) {
			return false
		}
		if dir == "." {
			dir = name
		} else {
			dir += "/" + name
		}
	}
	return true
}
