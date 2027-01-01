package audit

import (
	"path"
	"regexp"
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
	if why := f.mayBeTracked(p, name); why != "" {
		return "", false, why
	}
	return name, false, ""
}

// mayBeTracked says why the installed program name, asked for as asked, may be a
// file the project tracks.
func (f *follower) mayBeTracked(asked, name string) string {
	f.trackedAs("")
	if t, ok := f.programs[strings.ToLower(name)]; ok {
		return asked + " may be " + t + ", which the project tracks, so it is not followed"
	}
	if f.link != "" {
		return asked + " may go through " + f.link + ", which the project tracks, so it is not followed"
	}
	return ""
}

// plainProgram is a program's name or a package with a scope, with or without a
// version. npm takes a version that starts with a dot for a folder, and what
// archive matches for a file.
var (
	plainProgram = regexp.MustCompile(`^(?:@[\w.-]+/)?(\w[\w.-]*)(?:@[\w^~<>=-][\w.^~<>=-]*)?$`)
	archive      = regexp.MustCompile(`(?i)\.(?:tgz|tzst|tar(?:\.gz|\.zst)?)$`)
)

// harmless says an option of a runner changes nothing of what it runs.
func harmless(option string) bool {
	return slices.Contains([]string{"--", "-y", "--yes", "--no-install", "--bun", "-q", "--quiet", "-s", "--silent", "--version"}, option)
}

// behindRunner says why the program npx and the like are asked for is not read:
// what a runner does with a path is not shown, and a name may be a program the
// project tracks.
func (f *follower) behindRunner(words []string) string {
	run := unwrappedRunner(words)
	if len(run) == len(words) || pathOfProject(words[0]) {
		return ""
	}
	runner := path.Base(words[0])
	taken := words[:len(words)-len(run)]
	for _, w := range append(slices.Clone(taken), npmsOwn(runner, taken, run)...) {
		if strings.HasPrefix(w, "-") && !harmless(w) {
			return runner + " is given " + w + ", which is not followed"
		}
	}
	if len(run) == 0 {
		return ""
	}
	written := words[len(words)-len(run)]
	m := plainProgram.FindStringSubmatch(written)
	if m == nil || archive.MatchString(written) {
		return runner + " runs " + written + ", which is no plain name of a program, so it is not followed"
	}
	if isWrapper(m[1]) || handsOn(m[1]) {
		return runner + " runs " + m[1] + ", which runs something else, so it is not followed"
	}
	return f.mayBeTracked(m[1], m[1])
}

// npmsOwn are the words after the program that npm still reads as its own:
// without a -- it takes --package and --call from anywhere.
func npmsOwn(runner string, taken, run []string) []string {
	if runner != "npm" || slices.Contains(taken, "--") {
		return nil
	}
	if i := slices.Index(run, "--"); i >= 0 {
		run = run[:i]
	}
	var own []string
	for _, w := range run {
		if name, _, _ := strings.Cut(w, "="); name == "--package" || name == "--call" {
			own = append(own, w)
		}
	}
	return own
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
