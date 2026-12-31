package project

import (
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

const (
	reviewHead = "# Rules a review holds\n\n"
	reviewAsk  = "Ask each question of a change: those under \"Every change\", and those under a heading whose patterns a changed file matches. A line \"Asked only of files matching\" narrows its rule to them.\n" +
		"`gragas query review-rules-for-files --file <path>` lists them for the files of a change, and `gragas query --file <path>` gives every rule of a file.\n"
	reviewNone = "No rule in force is held by a review.\n"
	reviewTool = "A tool checks this rule too: only the question is yours.\n"
)

// reviewSection is a heading of the review file and the rules under it.
type reviewSection struct {
	head  string
	rules []model.ReviewRule
}

// ReviewFile is the text of a reviewer's file for rules, held to budget bytes:
// with their example pairs where they fit, else with the command that shows
// each pair, else as many as fit, those a tool checks cut first, and a line that
// counts the rules left out.
// A rule stands under the patterns of each group of groups that holds it, and
// one that none holds under the heading for every change.
func ReviewFile(rules []model.ReviewRule, groups []model.RuleGroup, budget int) string {
	if len(rules) == 0 {
		return reviewHead + reviewNone
	}
	sections := reviewSections(rules, groups)
	for _, code := range []bool{true, false} {
		if text, left := reviewText(sections, code, math.MaxInt); left == 0 && len(text) <= budget {
			return text
		}
	}
	text, _ := reviewText(sections, false, budget)
	return text
}

// reviewSections parts rules by the groups that hold them.
func reviewSections(rules []model.ReviewRule, groups []model.RuleGroup) []reviewSection {
	every, grouped := reviewSection{head: "Every change"}, map[string]bool{}
	var out []reviewSection
	for _, g := range groups {
		sec := reviewSection{head: groupOf(g) + ": " + quotedList(g.Patterns)}
		for _, r := range rules {
			if slices.ContainsFunc(g.Rules, func(x model.GroupRule) bool { return x.ID == r.ID }) {
				sec.rules, grouped[r.ID] = append(sec.rules, r), true
			}
		}
		if len(sec.rules) > 0 {
			out = append(out, sec)
		}
	}
	for _, r := range rules {
		if !grouped[r.ID] {
			every.rules = append(every.rules, r)
		}
	}
	if len(every.rules) > 0 {
		out = append([]reviewSection{every}, out...)
	}
	return out
}

// quotedList is patterns, each quoted and so on one line, parted by commas.
func quotedList(patterns []string) string {
	quoted := make([]string, len(patterns))
	for i, p := range patterns {
		quoted[i] = strconv.Quote(p)
	}
	return strings.Join(quoted, ", ")
}

// NarrowedTo is files, the patterns of a rule's own files, where they narrow
// what a review asks the rule of, and nil where it is asked as a rule without
// them: with none, with "repository" among them, or with one outside the
// grammar, which PatternFiles matches to every file.
func NarrowedTo(files []string) []string {
	for _, f := range files {
		if _, err := pathglob.Parse(f); f == "repository" || err != nil {
			return nil
		}
	}
	return files
}

// reviewText is the file of sections with as many entries as leave room, within
// budget, for the line that counts what is cut, and how many rules lack at least
// one of their places: a rule stands under every heading it belongs to, so one
// that is said once may still be cut further down. The entries of the rules a
// tool checks too are cut first, since another still asks what those ask.
func reviewText(sections []reviewSection, code bool, budget int) (string, int) {
	c := reviewCut{sections: sections, code: code, budget: budget, owed: map[string]int{},
		kept: make([][]string, len(sections)), size: len(reviewHead + reviewAsk)}
	for i, sec := range sections {
		c.kept[i] = make([]string, len(sec.rules))
		for _, r := range sec.rules {
			c.owed[r.ID]++
		}
	}
	c.left = len(c.owed)
	if c.keep(false) {
		c.keep(true)
	}
	var text strings.Builder
	text.WriteString(reviewHead + reviewAsk + cutLine(c.left))
	for i, sec := range sections {
		if entries := strings.Join(c.kept[i], ""); entries != "" {
			text.WriteString(sec.heading() + entries)
		}
	}
	return text.String(), c.left
}

// reviewCut is the entries of a review file taken in so far: their texts by
// section and rule, the bytes they make, the places each rule still lacks and
// the rules that lack one.
type reviewCut struct {
	sections   []reviewSection
	code       bool
	budget     int
	owed       map[string]int
	kept       [][]string
	size, left int
}

// keep takes in the entries of the rules a tool checks or of those it does not,
// and says whether all of them fit.
func (c *reviewCut) keep(checked bool) bool {
	for i, sec := range c.sections {
		for j, r := range sec.rules {
			if r.ToolChecked == checked && !c.take(i, j) {
				return false
			}
		}
	}
	return true
}

// take takes in the entry of rule j of section i where it fits.
func (c *reviewCut) take(i, j int) bool {
	id := c.sections[i].rules[j].ID
	next := reviewEntry(c.sections[i].rules[j], c.code)
	add, after := len(next), c.left
	if !slices.ContainsFunc(c.kept[i], func(entry string) bool { return entry != "" }) {
		add += len(c.sections[i].heading())
	}
	if c.owed[id] == 1 {
		after--
	}
	if c.budget != math.MaxInt && c.size+len(cutLine(after))+add > c.budget {
		return false
	}
	c.kept[i][j], c.size, c.left = next, c.size+add, after
	c.owed[id]--
	return true
}

// cutLine is the line in the head of a file that leaves out n rules somewhere.
func cutLine(n int) string {
	if n == 0 {
		return ""
	}
	return reviewMore(n)
}

// heading is the lines that open the section in the file.
func (s reviewSection) heading() string { return "\n## " + s.head + "\n" }

// reviewMore is the line that counts the rules the file leaves out somewhere.
func reviewMore(left int) string {
	return fmt.Sprintf("\n%d more: `gragas query review-rules` names every rule a review holds.\n", left)
}

// reviewEntry is one rule's lines. Each line of rulebook text stands behind a
// label, and each example inside a fence it cannot close.
func reviewEntry(r model.ReviewRule, code bool) string {
	var out strings.Builder
	out.WriteString("\n### " + r.ID + "\n\n")
	if r.Words != "" {
		out.WriteString("This project's words: " + r.Words + "\n")
	}
	if r.ToolChecked {
		out.WriteString(reviewTool)
	}
	if len(r.Files) > 0 {
		out.WriteString("Asked only of files matching: " + quotedList(r.Files) + ".\n")
	}
	for _, q := range r.Questions {
		out.WriteString("Ask: " + q.Question + "\n")
		if q.When != "" {
			out.WriteString("When: " + q.When + "\n")
		}
	}
	if !code || r.Pair == nil {
		out.WriteString("`gragas explain " + r.ID + "` shows its example pair.\n")
	} else {
		out.WriteString(example("Good", r.Pair.Good) + example("Bad", r.Pair.Bad))
	}
	return out.String()
}

var backticks = regexp.MustCompile("`+")

// language is what an example's extension may be to name its fence.
var language = regexp.MustCompile(`^[A-Za-z0-9]+$`)

// example is a file of a pair under its side, in a fence one backtick longer
// than any run in it.
func example(side string, t model.PairText) string {
	runs := backticks.FindAllString(t.Text, -1)
	fence := "```"
	if len(runs) > 0 {
		long := slices.MaxFunc(runs, func(a, b string) int { return len(a) - len(b) })
		fence = strings.Repeat("`", max(len(fence), len(long)+1))
	}
	body := t.Text
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	of := strings.TrimPrefix(path.Ext(t.File), ".")
	if !language.MatchString(of) {
		of = ""
	}
	// the file's name is the rulebook's, so it is held to one line.
	name := strings.Join(strings.Fields(t.File), " ")
	return "\n" + side + " (" + name + "):\n\n" + fence + of + "\n" + body + fence + "\n"
}
