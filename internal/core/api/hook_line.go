package coreapi

// The line of a harness's before-edit hook, which gragas prints and never
// writes.

import (
	"slices"
	"strings"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// standardQuery is the saved query a printed hook line runs.
const standardQuery = "rules-for-files"

// olderRefuses is said with the line: a build from before the line's flags
// takes them for a wrong call and ends it with the usage code, which a harness
// may read as a refusal of the edit.
const olderRefuses = "Everybody who works in this project needs the gragas that printed this line, or a later one: " +
	"an older one ends it with an error, and a harness may then refuse the edit."

// holeQuery is the word of a harness's hook line where the saved query stands.
const holeQuery = "{query}"

// hookLines is what an opt-in says of the before-edit hook of each harness of
// open that names one, with each of its words as say has it.
func hookLines(open []harnessHere, line LineMaker, say func(string) string) []string {
	var out []string
	for _, h := range open {
		if hook := h.spec.Hook; hook != nil {
			out = append(out, hookSetUp(*hook, line, say))
		}
	}
	return out
}

// hookSetUp says where hook goes and the line it runs: the words the plugin
// declares, with the standard saved query. A line that cannot be typed here is
// said by its words. A line that say would change is not given: a person would
// type the mask.
func hookSetUp(hook modelplugin.Hook, line LineMaker, say func(string) string) string {
	words := make([]string, len(hook.Argv))
	for i, w := range hook.Argv {
		words[i] = strings.ReplaceAll(w, holeQuery, standardQuery)
	}
	text := strings.Join(words, " ")
	if line != nil {
		if typed, err := lineOrWords(line, words); err == nil {
			text = typed
		}
	}
	matching := ""
	if hook.Matcher != nil {
		matching = ", matching " + modelplugin.Shown(say(*hook.Matcher))
	}
	out := "the before-edit hook in " + modelplugin.Shown(saidBy("/", hook.File, say)) + " is not set up, and no hook is written for you. " +
		olderRefuses + " Add one for the event " + modelplugin.Shown(say(hook.Event)) + matching
	changed := func(w string) bool { return saidBy("/", w, say) != w }
	if slices.ContainsFunc(words, changed) || say(text) != text {
		return out + ". The line it runs holds a word that is not shown, and is not given."
	}
	return out + ", that runs: " + text
}
