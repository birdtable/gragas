package project

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

const (
	reviewHead = "# Rules only a review holds\n\n"
	reviewAsk  = "No tool holds these rules. Ask each question of a change.\n"
	reviewNone = "No rule in force is held by review alone.\n"
)

// ReviewFile is the text of a reviewer's file for rules, held to budget bytes:
// with their example pairs where they fit, else with the command that shows
// each pair, else as many rules as fit and a line that counts the rest.
func ReviewFile(rules []model.ReviewRule, budget int) string {
	if len(rules) == 0 {
		return reviewHead + reviewNone
	}
	entries := func(code bool) []string {
		out := make([]string, len(rules))
		for i, r := range rules {
			out[i] = reviewEntry(r, code)
		}
		return out
	}
	head := reviewHead + reviewAsk
	for _, code := range []bool{true, false} {
		if text := head + strings.Join(entries(code), ""); len(text) <= budget {
			return text
		}
	}
	all := entries(false)
	text, n := head, 0
	more := func(left int) string {
		return fmt.Sprintf("\n%d more: `gragas query review-rules` names the rules only a review holds.\n", left)
	}
	for n < len(all) && len(text)+len(all[n])+len(more(len(all)-n-1)) <= budget {
		text += all[n]
		n++
	}
	return text + more(len(all)-n)
}

// reviewEntry is one rule's lines. Each line of rulebook text stands behind a
// label, and each example inside a fence it cannot close.
func reviewEntry(r model.ReviewRule, code bool) string {
	var out strings.Builder
	out.WriteString("\n## " + r.ID + "\n\n")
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
