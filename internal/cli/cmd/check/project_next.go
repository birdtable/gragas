package check

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// nextRow is what cures a not-ready cause, in the words docs/settings.md and
// docs/commands.md use, and why it comes where it does.
type nextRow struct {
	cause model.GateCause
	next  string
	why   string
}

// nextOrder is the one table of the Next line of a not-ready project check,
// in the order the lines come first: a run held by more than one cause says
// the first row's line, and says why. The history and the base
// come before the tools, since the names, the tracked files and the counts
// read nothing without them, and a tool run again leaves them as they were.
func nextOrder() []nextRow {
	return []nextRow{
		{model.CauseHistory, "name git in the programs.git setting, and run in the top folder of the repository", "nothing of the history is read until it opens"},
		{model.CauseNoFiles, "git add the project's files", "the names, the counts and the file sets are read over the files git tracks"},
		{model.CauseBase, "fetch the base ref, or set base-ref (GRAGAS_BASE_REF) to one this clone has", "the counts are held against the merge base"},
		{model.CausePlugin, "gragas version", "a plugin that was not run judges nothing"},
		{model.CauseBuild, "install the project's packages", "the installed files are held to the release where they lie"},
		{model.CauseVersion, "install each tool the ending names at a version its plugin serves, or take a release of the plugin that serves it", "a tool outside its plugin's versions may judge in another way"},
		{model.CausePlaced, "mend what the ending says of each placed file and its line", "a placed rule holds only where its tool loads the file"},
		{model.CauseTaskfile, "write the Taskfile line the ending names as it says", "no tier is judged from a file that is not read"},
		{model.CauseTool, "gragas tools", "the tool rows are judged by the tools themselves"},
		{model.CauseNamesList, "set names-file (GRAGAS_NAMES_FILE) to a private file this account can read", "the names check reads its list first"},
		{model.CauseText, "fix the text the ending names: it must be there, readable, under 8 MiB, owned by this account and not writable by others", "the names check reads the texts named"},
		{model.CauseFile, "make each file the ending names readable and under 8 MiB, or take it out of the change", "a file that was not counted may hold a new line"},
		{model.CauseBaseCopy, "take the counted lines out of each file the ending names: its copy at the merge base is past 8 MiB and could not be counted", "a counted line cannot be told from an old one without that copy"},
		{model.CauseConfig, "write the config the ending names as YAML that parses, with a set of linters that can be listed", "the linters it switches off are held against the merge base"},
		{model.CauseFolders, "name the folders that hold the project's scripts in check_folders of the checks file", "a script is asked for a caller only in those folders"},
		{model.CauseEmptyPlace, "mend each pattern the ending names, take its place out of the pin until the file is there, or skip the rule with a reason", "a place that takes in no file is checked nowhere"},
		{model.CausePrivate, "set \"private\": true in .gragas/pin.json, or write a skip with a reason for each rule the ending names", "a rule that was not checked is not held"},
	}
}

// nextOf is the Next line of a not-ready project check, from the causes of its
// rows that end the run (never from a message), and the sentence that says
// which comes first when more than one holds. Of the rows of one cause the
// first says the line: its own, or the cause's. A row with no cause is the tool
// cause, as every row was before the cause was set.
func nextOf(p model.ProjectCheck) (next, because string) {
	if add := addThem(p.Unjudged()); add != "" {
		return add, ""
	}
	held := map[model.GateCause]bool{}
	own := map[model.GateCause]string{}
	for _, n := range p.Unjudged() {
		c := n.Cause
		if c == "" {
			c = model.CauseTool
		}
		if !held[c] {
			held[c], own[c] = true, ownLine(n)
		}
	}
	var first *nextRow
	var more []string
	rows := nextOrder()
	for i, r := range rows {
		if !held[r.cause] {
			continue
		}
		if first == nil {
			first = &rows[i]
			continue
		}
		more = append(more, string(r.cause))
	}
	if first == nil {
		return "gragas tools", ""
	}
	if len(more) > 0 {
		because = "first the " + string(first.cause) + " cause, then " + joinWords(more) + ": " + first.why
	}
	if line := own[first.cause]; line != "" {
		return line, because
	}
	return first.next, because
}

// addThem is the line that adds the files to git, where every row of rows is
// about a file git does not track, and "" where one is about another thing.
func addThem(rows []model.NotChecked) string {
	var files []string
	for _, n := range rows {
		if n.Untracked == "" {
			return ""
		}
		if !slices.Contains(files, n.Untracked) {
			files = append(files, n.Untracked)
		}
	}
	if len(files) == 0 {
		return ""
	}
	return addLine(files...)
}

// addLine is the one line that adds files, each a word of a command line, to
// git.
func addLine(files ...string) string {
	return "git add -- " + strings.Join(files, " ") + ", then gragas check"
}

// ownLine is the line of the row n alone, "" where its cause's line does: a
// row about a file git does not track is cured by adding it, and a refused
// module from the list of plugins.
func ownLine(n model.NotChecked) string {
	if n.Next == "" && n.Untracked != "" {
		return addLine(n.Untracked)
	}
	if n.Next == "" && n.Cause == model.CausePlugin && n.Refused {
		return "gragas plugin list"
	}
	return n.Next
}

func joinWords(w []string) string {
	if len(w) == 1 {
		return w[0]
	}
	return joinWords(w[:len(w)-1]) + " and " + w[len(w)-1]
}
