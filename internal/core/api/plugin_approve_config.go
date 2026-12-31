package coreapi

import (
	"strings"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// configReads is what a manifest's config lets gragas open in the project, and
// what it changes in how rules are said to be held, one line each in plain
// words, for the screen before the yes; none for a tool that takes no config
// file. say is put on every word of the manifest.
func configReads(c *modelplugin.ToolConfig, say func(string) string) []string {
	if c == nil {
		return nil
	}
	lines := []string{"the project's config: " + shownNames(c.Files, say)}
	if len(c.Beside) > 0 {
		lines = append(lines, "nothing is compared where one of these is there: "+shownNames(c.Beside, say))
	}
	if c.AtRepository != nil && *c.AtRepository {
		lines = append(lines, "in a project in a folder of its repository, those names are looked for at the repository's root too, and no file there is read")
	}
	if c.RuleFiles != nil {
		lines = append(lines, ruleFileReads(c.RuleFiles, say)...)
	}
	if c.Project != nil && *c.Project {
		lines = append(lines, "reads other files of the project: tracked files, within the read step's counts and sizes")
	}
	if c.Target != nil {
		lines = append(lines, "the plugin is told it reads: "+shownNames([]string{string(*c.Target)}, say))
	}
	if c.Sets != nil {
		lines = append(lines, setLine(c.Sets, say))
	}
	return lines
}

// ruleFileReads is the lines of a tool that keeps each rule in a file.
func ruleFileReads(r *modelplugin.ConfigRules, say func(string) string) []string {
	keys := []string{r.Dirs}
	if r.Utils != nil {
		keys = append(keys, *r.Utils)
	}
	lines := []string{"rule files (" + shownNames(r.Ext, say) + ") in the folders the config names at " +
		shownNames(keys, say) + ", given to the plugin as " + shownNames([]string{r.As}, say)}
	if len(r.Unsure) > 0 {
		lines = append(lines, "with one of these keys in the config, no rule is said to be held: "+shownNames(r.Unsure, say))
	}
	return lines
}

// setLine is how the config switches the tool's checks, all of it, so that any
// move of it moves the line.
func setLine(s *modelplugin.ConfigSets, say func(string) string) string {
	words := make([]string, len(s.Of))
	for i, w := range s.Of {
		words[i] = shownNames([]string{w.Word}, say) + " = " + shownNames(w.Names, say)
	}
	return "sets of checks: named at " + shownNames(s.Default, say) + ", added to at " + shownNames(s.Enable, say) +
		", taken from at " + shownNames(s.Disable, say) + ", " + shownNames([]string{s.Unset}, say) + " when absent, " +
		shownNames([]string{s.Every}, say) + " holds every name; " + strings.Join(words, "; ")
}

// shownNames is names as shown text, in one line.
func shownNames(names []string, say func(string) string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = modelplugin.Shown(say(n))
	}
	return strings.Join(out, ", ")
}
