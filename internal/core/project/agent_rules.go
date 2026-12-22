package project

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// AgentRulesBudget is the most bytes of one rule file, front matter included:
// about a thousand tokens, since a harness loads the file whenever a file of its
// patterns is edited. It is a constant: a rulebook setting for it would be a new
// field of the contract.
const AgentRulesBudget = 4096

// AgentRules are the rule files of the groups, in the harness's folder: each
// named for its rulebook, part and tags, those left out after "-not-", with the index's extension, attached by
// the harness's pattern field and held to budget bytes. A harness with no
// pattern field has none: it gets its index file alone.
func AgentRules(groups []model.RuleGroup, harness plugin.HarnessSpec, budget int) []model.AgentFile {
	if harness.FilePattern == nil {
		return nil
	}
	out := make([]model.AgentFile, len(groups))
	for i, g := range groups {
		name := g.Rulebook + "-" + g.Part
		if len(g.Tags) > 0 {
			name += "-" + strings.Join(g.Tags, "+")
		}
		if len(g.Excluded) > 0 {
			name += "-not-" + strings.Join(g.Excluded, "+")
		}
		name = strings.NewReplacer(":", "-", "/", "-").Replace(name)
		out[i] = model.AgentFile{
			Path: path.Join(harness.Folder, name+path.Ext(harness.Index)),
			Text: ruleFile(g, *harness.FilePattern, budget),
		}
	}
	return out
}

// ruleFile is the text of g's file: the rules with their pages where they fit
// budget, else without, else as many as fit and a line that counts the rest.
func ruleFile(g model.RuleGroup, field plugin.FilePattern, budget int) string {
	of := "For files of the " + g.Part + " part"
	if len(g.Tags) > 0 {
		of = "For files tagged " + strings.Join(g.Tags, " or ")
	}
	if len(g.Excluded) > 0 {
		of += ", but not files tagged " + strings.Join(g.Excluded, " or ")
	}
	head := frontMatter(g.Patterns, field) +
		"# Rules no tool is proven to check\n\n" + of + ". No tool is proven to check these: hold them yourself.\n\n"
	lines := func(pages bool) []string {
		out := make([]string, len(g.Rules))
		for i, r := range g.Rules {
			out[i] = r.ID + ": " + r.Statement
			if pages && r.Page != "" {
				out[i] += " " + r.Page
			}
			out[i] += "\n"
		}
		return out
	}
	for _, pages := range []bool{true, false} {
		if text := head + strings.Join(lines(pages), ""); len(text) <= budget {
			return text
		}
	}
	all := lines(false)
	text, n := head, 0
	more := func(left int) string {
		return fmt.Sprintf("%d more: `gragas explain <path>` gives the rules a file is held to.\n", left)
	}
	for n < len(all) && len(text)+len(all[n])+len(more(len(all)-n-1)) <= budget {
		text += all[n]
		n++
	}
	return text + more(len(all)-n)
}

// frontMatter attaches a file to patterns by the harness's field, as a list or
// as one string.
func frontMatter(patterns []string, field plugin.FilePattern) string {
	out := "---\n" + field.Field + ":"
	if field.Separator != nil {
		return out + " " + strconv.Quote(strings.Join(patterns, *field.Separator)) + "\n---\n"
	}
	for _, p := range patterns {
		out += "\n  - " + strconv.Quote(p)
	}
	return out + "\n---\n"
}
