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
// {table}. Only run_line and run_line_shown take them, outside a substitution,
// and {build} only beside {table}. A line with {table} runs the copy check
// holds: the one below resolve_from, under the name the npm locate reads. So
// {build} stands as a folder directly after <resolve_from>/ and nowhere else,
// where no name of a package means anything to a shell.
func judgeRunTable(m plugin.Tool) error {
	w := m.Wiring
	if w == nil {
		return nil
	}
	if err := judgeNoRunWords("/wiring/run_line_all", w.RunLineAll); err != nil {
		return err
	}
	if err := judgeNoRunWords("/wiring/run_line_config", w.RunLineConfig); err != nil {
		return err
	}
	if b := w.Baseline; b != nil {
		if err := judgeNoRunWords("/wiring/baseline/command", b.Command); err != nil {
			return err
		}
	}
	if err := judgeTableLine(m, "run_line", w.RunLine); err != nil {
		return err
	}
	return judgeTableLine(m, "run_line_shown", w.RunLineShown)
}

// judgeTableLine is judgeRunTable of the one line wiring holds under name.
func judgeTableLine(m plugin.Tool, name string, held *string) error {
	if held == nil {
		return nil
	}
	line := *held
	refused := func(why string) error { return &ManifestError{Path: "/wiring/" + name, Why: why} }
	if strings.Contains(line, tableWord) && strings.Contains(line, "$(") {
		return refused("a " + name + " with {table} takes no $( )")
	}
	if !strings.Contains(line, tableWord) {
		if strings.Contains(line, buildWord) {
			return refused("{build} stands only beside {table}")
		}
		return nil
	}
	if m.Locate == nil || m.Locate.Npm == nil || m.ResolveFrom == nil {
		return refused("a " + name + " with {table} needs locate (manifest, name and version) and resolve_from: the copy it runs is the one check holds")
	}
	folder := *m.ResolveFrom + "/"
	parts := strings.Split(line, buildWord)
	if len(parts) == 1 {
		return refused("a " + name + " with {table} holds " + plugin.Shown(folder+buildWord+"/") + ", so that it names the copy check holds")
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

// judgeNoRunWords refuses {build} and {table} in a line that takes neither.
func judgeNoRunWords(at string, line *string) error {
	if line != nil && (strings.Contains(*line, buildWord) || strings.Contains(*line, tableWord)) {
		return &ManifestError{Path: at, Why: "only run_line and run_line_shown take {build} and {table}"}
	}
	return nil
}
