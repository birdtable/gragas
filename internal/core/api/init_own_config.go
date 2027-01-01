package coreapi

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// pointedBy is the word of s's command that names the placed file, for a
// sentence about a run without it.
func pointedBy(s *plugin.Setting) string {
	if i := slices.IndexFunc(s.Argv.Argv, func(w string) bool { return strings.HasPrefix(w, "-") }); i >= 0 {
		word, _, _ := strings.Cut(s.Argv.Argv[i], "=")
		return word
	}
	return "the words that name its placed file"
}

// ownFix is what to do with a config of tool's own that stands where tool takes
// it by itself, for a project in folder.
func (p toPlace) ownFix(folder, tool string) string {
	if own, ok := p.owns[tool]; ok {
		return "move its lines to " + path.Join(folder, ".gragas", presetsDir, tool, own) + " and delete it"
	}
	return "delete it, so that the placed file is the one config of " + tool
}

// ownConfig is the config of tool's own that stands in the project's folder, by
// its name there, where tool is pointed at its placed file: tool takes it when
// it runs without the words that name that file. held are the files placed.
func (o ownSettings) ownConfig(from toPlace, tool string, held []model.LockFile) (string, bool) {
	s := from.settings[tool]
	if s == nil || s.Argv == nil {
		return "", false
	}
	for _, name := range from.spellings(tool, from.configs[tool]) {
		if slices.ContainsFunc(held, func(h model.LockFile) bool { return h.Path == name }) {
			continue
		}
		if _, err := o.tree.Stat(o.root, path.Join(o.folder, name)); err == nil {
			return name, true
		}
	}
	return "", false
}

// ownConfigSteps are the steps init names for each config of a tool's own that
// stands in the project's folder, where the tool is pointed at its placed file:
// what check's row would ask for, with the command that places the file again.
// init moves and deletes nothing. held are the files placed, and a tool whose
// name in the record waits for the move has the command that records its lines.
func (o ownSettings) ownConfigSteps(from toPlace, held []model.LockFile, seen *weakerSeen) []string {
	var out []string
	for _, tool := range from.tools() {
		name, stands := o.ownConfig(from, tool, held)
		if !stands {
			continue
		}
		step := o.say(tool) + " takes " + o.say(path.Join(o.folder, name)) + " when it runs without " + o.say(pointedBy(from.settings[tool])) + "; " + from.ownFix(o.folder, tool)
		if _, ok := from.owns[tool]; ok {
			step += ", then type gragas preset --apply"
			if seen.waits(tool) && from.recordable(tool) {
				// a read of the config gets the placed file only once git tracks it
				step += ", add the placed files to git and then gragas upgrade --apply"
			}
		}
		out = append(out, step)
	}
	return out
}
