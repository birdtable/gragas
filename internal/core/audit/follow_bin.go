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
// the path as a file, why says the step is not followed. The shell may be in
// another folder than the text says, through CDPATH or a cd that fails, so a
// program of that name the project tracks in any folder, and a tracked link on
// the way to one, leave the step not followed too.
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
	name = path.Base(p)
	if t, ok := f.programs[strings.ToLower(name)]; ok {
		return "", false, p + " may be " + t + ", which the project tracks, so it is not followed"
	}
	if f.link != "" {
		return "", false, p + " may go through " + f.link + ", which the project tracks, so it is not followed"
	}
	return name, false, ""
}

// trackedAs is the tracked path that is p, whatever the case of its letters.
func (f *follower) trackedAs(p string) (string, bool) {
	if f.folded == nil {
		f.folded, f.programs = make(map[string]string, len(f.in.Tracked)), map[string]string{}
		for _, t := range f.in.Tracked {
			low := strings.ToLower(t)
			f.folded[low] = t
			if strings.HasSuffix(path.Dir("/"+low), "/"+installedBin) {
				f.programs[path.Base(low)] = t
			}
			if base := path.Base(low); f.link == "" && (base == "node_modules" || base == ".bin") {
				f.link = t
			}
		}
	}
	t, ok := f.folded[strings.ToLower(p)]
	return t, ok
}

// plainBin says a word is a plain path that ends in node_modules/.bin/<name>.
func plainBin(word string) bool {
	if strings.ContainsAny(word, "$`*?[{\\") || strings.Contains(word, unknownWord) || strings.Contains(word, "..") ||
		strings.HasPrefix(word, "/") || strings.HasPrefix(word, "~") || strings.HasSuffix(word, "/") {
		return false
	}
	dir, name := path.Split(path.Join(word))
	dir = strings.TrimSuffix(dir, "/")
	return name != "" && name != "." && (dir == installedBin || strings.HasSuffix(dir, "/"+installedBin))
}
