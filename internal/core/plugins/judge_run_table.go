package plugins

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

const (
	buildWord = "{" + plugin.HoleBuild + "}"
	tableWord = "{" + plugin.HoleTable + "}"
)

// judgeRunTable holds the two words gragas fills from the release, {build} and
// {table}. Only run_line takes them, outside a substitution, and {build} only
// beside {table}. A line with {table} runs the copy check holds: the one below
// resolve_from, under the name the npm locate reads. So {build} stands as a
// folder directly after <resolve_from>/ and nowhere else, where no name of a
// package means anything to a shell.
func judgeRunTable(m plugin.Tool) error {
	w := m.Wiring
	if w == nil {
		return nil
	}
	if err := judgeNoRunWords("/wiring/run_line_all", w.RunLineAll); err != nil {
		return err
	}
	if b := w.Baseline; b != nil {
		if err := judgeNoRunWords("/wiring/baseline/command", b.Command); err != nil {
			return err
		}
	}
	if w.RunLine == nil {
		return nil
	}
	line := *w.RunLine
	refused := func(why string) error { return &ManifestError{Path: "/wiring/run_line", Why: why} }
	if strings.Contains(line, tableWord) && strings.Contains(line, "$(") {
		return refused("a run_line with {table} takes no $( )")
	}
	if !strings.Contains(line, tableWord) {
		if strings.Contains(line, buildWord) {
			return refused("{build} stands only beside {table}")
		}
		return nil
	}
	if m.Locate == nil || m.Locate.Npm == nil || m.ResolveFrom == nil {
		return refused("a run_line with {table} needs locate (manifest, name and version) and resolve_from: the copy it runs is the one check holds")
	}
	folder := *m.ResolveFrom + "/"
	parts := strings.Split(line, buildWord)
	if len(parts) == 1 {
		return refused("a run_line with {table} holds " + plugin.Shown(folder+buildWord+"/") + ", so that it names the copy check holds")
	}
	if !buildsFrom(parts, folder) {
		return refused("{build} stands only as the folder directly after " + plugin.Shown(folder) + " at the start of a word, with no .. after it")
	}
	return nil
}

// buildsFrom says that each {build}, where parts is the line cut at them, stands
// directly after folder. A word starts at the line's start or after a space, so
// nothing stands before the folder, and no .. follows.
func buildsFrom(parts []string, folder string) bool {
	for i := 1; i < len(parts); i++ {
		before, isFolder := strings.CutSuffix(parts[i-1], folder)
		starts := isFolder && (before == "" && i == 1 || strings.HasSuffix(before, " "))
		word, _, _ := strings.Cut(parts[i], " ")
		if !starts || !strings.HasPrefix(word, "/") || slices.Contains(strings.Split(word, "/"), "..") {
			return false
		}
	}
	return true
}

// judgeNoRunWords refuses {build} and {table} in a line that is not run_line.
func judgeNoRunWords(at string, line *string) error {
	if line != nil && (strings.Contains(*line, buildWord) || strings.Contains(*line, tableWord)) {
		return &ManifestError{Path: at, Why: "only run_line takes {build} and {table}"}
	}
	return nil
}
