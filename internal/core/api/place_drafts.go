package coreapi

// The lines of the project's own linter files that no rule explains, each
// offered in init's plan as the draft of an own rule. Nothing is written: a
// draft is the person's text.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

const (
	draftsTitle = "Your lines no rule explains, each with a draft you may copy into language/<name>/rules/drafts.jsonl of your own folder, naming the folder and <name> as own and name in the pin"
	// standInName begins the drafts of a pin with no name of its own
	standInName = "myproject"
	mostDrafts  = 20
	// mostSet is the longest text of a line a draft holds
	mostSet = 200
)

// drafts are the drafts of one plan.
type drafts struct {
	name  string
	taken map[model.RuleID]bool
	seen  map[string]bool
	rows  []project.Said
	next  int
	left  int
}

// newDrafts drafts under name, the pin's, and takes none of the ids of taken.
func newDrafts(name string, taken []model.RuleID) *drafts {
	if name == "" {
		name = standInName
	}
	d := &drafts{name: name, taken: map[model.RuleID]bool{}, seen: map[string]bool{}}
	for _, id := range taken {
		d.taken[id] = true
	}
	return d
}

// add drafts a rule for line, which tool's plugin found no rule for. held is
// the text of the line where it was read.
func (d *drafts) add(tool string, line plugin.CompareLine, held func() string) {
	theirs := canonText(line.Theirs)
	at := tool + "\x00" + line.File + "\x00" + strconv.Itoa(line.Line) + "\x00" + theirs
	if d.seen[at] {
		return
	}
	d.seen[at] = true
	if len(d.seen) > mostDrafts {
		d.left++
		return
	}
	id := ""
	for id == "" || d.taken[model.RuleID(id)] {
		d.next++
		id = d.name + ".drafts." + strconv.Itoa(d.next)
	}
	// past the bound a line is counted, and its text is not fetched
	text := held()
	// a config that is code has a value and no line
	if text == "" {
		text = theirs
	}
	d.rows = append(d.rows,
		func(say func(string) string) string {
			where := plugin.Shown(saidBy("/", line.File, say))
			if line.Line > 0 {
				where += ":" + strconv.Itoa(line.Line)
			}
			return where
		},
		func(say func(string) string) string {
			// a name the list hides stands in no id
			shown := id
			if say(d.name) != d.name {
				shown = standInName + strings.TrimPrefix(id, d.name)
			}
			// a long text is left out whole, before any mask reads it: a cut
			// can split a name
			set := ""
			if len(text) <= mostSet {
				set, _ = saidFileLine(strings.TrimPrefix(text, "- "), say)
			}
			return "  " + DraftRow(shown, say(tool), set)
		})
}

// DraftRow is the row of an own rule that init's plan drafts, without its
// line's end: id, and a statement of what tool is set to. A line whose text a
// statement cannot hold, as a second sentence or a passive one, or with no set
// given, is left to the person to write.
func DraftRow(id, tool, set string) string {
	// a statement reads {word} as a term, and has no way to write a brace
	braces := strings.NewReplacer("{", `\u007b`, "}", `\u007d`)
	start := "Keep the " + braces.Replace(plugin.Shown(tool)) + " setting"
	statement := start + " " + braces.Replace(plugin.Shown(set))
	if set == "" || !format.StatementStands(statement) {
		statement = start + " that your file holds, and write here what it sets."
	}
	row, err := canon.Encode(canon.Object{
		"id":        canon.String(id),
		"statement": canon.String(statement),
	}, canon.Canonical)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(string(row), "\n")
}

// said are the rows of the drafts, and how many lines the bound left out.
func (d *drafts) said() []project.Said {
	if d.left == 0 {
		return d.rows
	}
	more := fmt.Sprintf("%d more lines no rule explains are not listed", d.left)
	return append(d.rows, func(func(string) string) string { return more })
}
