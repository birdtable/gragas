package audit

import (
	"path"
	"slices"
	"strings"
)

// installedBin is where a package manager puts the programs of the packages it
// installed.
const installedBin = "node_modules/.bin"

// installed reads words[0] in s where it is a path to an installed program: the
// command of that name, which takes the way of every command. Where the project
// tracks the file, it is a script of the project, and where it tracks a part of
// the path as a file, why says the step is not followed.
func (f *follower) installed(word string, s shellState) (name string, script bool, why string) {
	if !plainBin(word) {
		return "", false, ""
	}
	folder := ""
	if s.away != "" {
		dir, ok := strings.CutPrefix(s.away, "after `cd ")
		if !ok {
			return "", false, ""
		}
		folder = strings.TrimSuffix(dir, "`")
	}
	p := path.Join(folder, word)
	if slices.Contains(f.in.Tracked, p) {
		// in another folder, call says that it is not followed
		return "", s.away == "", ""
	}
	// a file system that takes no account of case finds a tracked part too
	parts := strings.Split(p, "/")
	for i := range parts {
		if t, ok := f.trackedAs(strings.Join(parts[:i+1], "/")); ok {
			return "", false, p + " goes through " + t + ", which the project tracks, so it is not followed"
		}
	}
	return path.Base(p), false, ""
}

// trackedAs is the tracked path that is p, whatever the case of its letters.
func (f *follower) trackedAs(p string) (string, bool) {
	if f.folded == nil {
		f.folded = make(map[string]string, len(f.in.Tracked))
		for _, t := range f.in.Tracked {
			f.folded[strings.ToLower(t)] = t
		}
	}
	t, ok := f.folded[strings.ToLower(p)]
	return t, ok
}

// plainBin says a word is a plain path that ends in node_modules/.bin/<name>.
func plainBin(word string) bool {
	if strings.ContainsAny(word, "$`*?[{") || strings.Contains(word, unknownWord) || strings.Contains(word, "..") ||
		strings.HasPrefix(word, "/") || strings.HasPrefix(word, "~") || strings.HasSuffix(word, "/") {
		return false
	}
	dir, name := path.Split(path.Clean(word))
	dir = strings.TrimSuffix(dir, "/")
	return name != "" && name != "." && (dir == installedBin || strings.HasSuffix(dir, "/"+installedBin))
}
