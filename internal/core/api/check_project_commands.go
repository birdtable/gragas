package coreapi

// What the commands in the project's files do with a tool's program, read
// loosely: a step of a CI file, a hook or a script, and the folders it changes
// to.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
)

// toolStep is one stretch of a file of commands that runs a tool's program.
type toolStep struct {
	// starts are the folders the stretch starts in, from the root, and dirs
	// those a command runs the program in without naming a config.
	starts, dirs []string
	// configs are those a command hands the program by a flag, each from the
	// folder the stretch starts in.
	configs []string
	// build is a command that asks it to build, which may take in more than
	// it names.
	build bool
	// moved says that the folder of a command is not read from its words.
	moved bool
	// plain are the folders a command runs the program in without naming a
	// package, and packages the packages a command names.
	plain    []string
	packages []namedPackage
	// unsure are the folders of a command whose only path may be the value of
	// a flag.
	unsure []string
}

// namedPackage is a path a command names packages by, and the folder it runs in.
type namedPackage struct{ dir, path string }

// readCommands is the text of a file of commands, "" where there is none, and
// whether one is there that was not read.
func readCommands(repo fs.FS, file string) (text string, unread bool) {
	text, err := readCapped(repo, file)
	switch {
	case err == nil:
		return text, false
	case linked(repo, file):
		return "", true
	}
	return "", !errors.Is(err, fs.ErrNotExist) && !underAFile(repo, file)
}

// stretchesOf are the pieces of a file of commands that each run in one folder:
// the commands of a package.json one by one, and of any other file what stands
// between two list items, a command over two lines joined and no comment kept.
// In a taskfile and a file of lefthook a key ends it too: no item need part the
// commands of two of them.
func stretchesOf(name, text string) []string {
	if path.Base(name) == npmScriptsFile {
		var out map[string]any
		if json.Unmarshal([]byte(text), &out) != nil {
			return nil // npm runs no command of a file it cannot read
		}
		var commands []string
		for _, key := range []string{"scripts", "lint-staged", "simple-git-hooks", "husky"} {
			commands = append(commands, commandsIn(out[key])...)
		}
		return commands
	}
	var out []string
	var one strings.Builder
	keyed := startsBeside(name)
	for line := range strings.Lines(strings.ReplaceAll(text, "\\\n", " ")) {
		if strings.HasPrefix(strings.TrimSpace(line), "- ") || keyed && opensKey(line) {
			out = append(out, one.String())
			one.Reset()
		}
		one.WriteString(strings.TrimRight(uncommented(strings.TrimRight(line, "\n")), "\r") + "\n")
	}
	return append(out, one.String())
}

// opensKey says whether line starts with a key of a mapping.
func opensKey(line string) bool {
	words := strings.Fields(line)
	return len(words) > 0 && strings.HasSuffix(words[0], ":")
}

// commandsIn are the strings that v holds.
func commandsIn(v any) []string {
	var out []string
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		for _, one := range v {
			out = append(out, commandsIn(one)...)
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			out = append(out, commandsIn(v[key])...)
		}
	}
	return out
}

// stepsOf are the stretches of the file at name, whose text is text, that run
// program. A command of a package.json, a taskfile or a file of lefthook runs
// from the file's folder, and a stretch of any other file from the root. Where
// lines are given, a command runs the program only with the words of one of
// them, and only such a command is among plain, packages and unsure.
func stepsOf(name, text, program string, lines ...[]string) []toolStep {
	runsIn := "."
	if startsBeside(name) {
		runsIn = path.Dir(name)
	}
	var out []toolStep
	moved := movesElsewhere(name, text)
	for _, s := range stretchesOf(name, text) {
		starts := workingDirectories(s)
		if len(starts) == 0 {
			starts = []string{""}
		}
		read := commandReader{program: program, lines: lines}
		if len(lines) > 0 {
			s = strings.ReplaceAll(s, "\\\n", " ")
		}
		for line := range strings.Lines(s) {
			read.line(line)
		}
		step := read.step
		if len(step.dirs) == 0 && len(step.configs) == 0 && len(step.plain) == 0 && len(step.unsure) == 0 && len(step.packages) == 0 && !step.build {
			continue
		}
		step.moved = step.moved || moved
		step.startIn(runsIn, starts)
		out = append(out, step)
	}
	return out
}

// startIn places the folders of s, read from where its stretch starts, under
// each of starts, themselves read from runsIn.
func (s *toolStep) startIn(runsIn string, starts []string) {
	dirs, plain, packages, unsure := s.dirs, s.plain, s.packages, s.unsure
	s.dirs, s.plain, s.packages, s.unsure = nil, nil, nil, nil
	for _, start := range starts {
		s.moved = s.moved || varies(start)
		at := path.Join(runsIn, start)
		s.starts = append(s.starts, at)
		for _, dir := range dirs {
			s.dirs = append(s.dirs, path.Join(at, dir))
		}
		for _, dir := range plain {
			s.plain = append(s.plain, path.Join(at, dir))
		}
		for _, dir := range unsure {
			s.unsure = append(s.unsure, path.Join(at, dir))
		}
		for _, p := range packages {
			s.packages = append(s.packages, namedPackage{path.Join(at, p.dir), p.path})
		}
	}
}

// startsBeside says whether the commands of the file at name run from its
// folder.
func startsBeside(name string) bool {
	base := strings.ToLower(path.Base(name))
	return base == npmScriptsFile || strings.HasPrefix(base, "taskfile") || strings.Contains(base, "lefthook")
}

// movesElsewhere says whether the file holds what sets a folder in a way that
// is not followed: a default of a CI file, the folder of a task or of a hook,
// and a change of folder in GitLab's lists, whose items share a shell.
func movesElsewhere(name, text string) bool {
	base := strings.ToLower(path.Base(name))
	var keys []string
	switch {
	case base == npmScriptsFile:
		return false
	case strings.HasPrefix(base, "taskfile"):
		keys = []string{"dir:"}
	case strings.Contains(base, "lefthook"):
		keys = []string{"root:"}
	case strings.Contains(base, "gitlab-ci"):
		keys = []string{"cd"}
	}
	words := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(" \t\r\n{},\"'", r) })
	return strings.Contains(text, "defaults:") || slices.ContainsFunc(keys, func(key string) bool { return slices.Contains(words, key) })
}

// workingDirectories are the folders the stretch s says it runs in.
func workingDirectories(s string) []string {
	var out []string
	words := strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\r\n\"'`", r) })
	for i, word := range words {
		if word == "working-directory:" && i+1 < len(words) {
			out = append(out, words[i+1])
		}
	}
	return out
}

// varies says whether word holds what a shell or a CI fills in.
func varies(word string) bool { return strings.ContainsAny(word, "$*") }

// folderOfNamed is the folder of the config that a command names, read from the
// first of from that holds it, or from the first where none does.
func folderOfNamed(repo fs.FS, from []string, config string) string {
	for _, dir := range from {
		at := path.Join(dir, config)
		if info, err := fs.Stat(repo, at); err == nil {
			if info.IsDir() {
				return at
			}
			return path.Dir(at)
		}
	}
	return path.Dir(path.Join(from[0], config))
}
