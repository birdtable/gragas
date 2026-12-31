package project

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// AgentRulesBudget is the most bytes of one rule file, front matter included:
// about a thousand tokens, since a harness loads the file whenever a file of its
// patterns is edited. It is a constant: a rulebook setting for it would be a new
// field of the contract.
const AgentRulesBudget = 4096

// AgentRules are the rule files of the groups, in the harness's folder, each
// named as ruleNames says, with the index's extension, attached by the
// harness's pattern field and held to budget bytes. A harness with no pattern
// field has none: it gets its index file alone. A pattern the field cannot say
// is an error.
func AgentRules(groups []model.RuleGroup, harness plugin.HarnessSpec, budget int) ([]model.AgentFile, error) {
	if harness.FilePattern == nil {
		return nil, nil
	}
	out := make([]model.AgentFile, len(groups))
	for i, name := range ruleNames(groups) {
		text, err := ruleFile(groups[i], *harness.FilePattern, budget)
		if err != nil {
			return nil, err
		}
		out[i] = model.AgentFile{Path: path.Join(harness.Folder, name+path.Ext(harness.Index)), Text: text}
	}
	return out, nil
}

// ruleNames is a file name for each group, no two alike: its rulebook, part and
// tags, those left out after "-not-". Two groups whose words read the same, as
// a:b-c and a-b:c do, end in the digest of what each is.
func ruleNames(groups []model.RuleGroup) []string {
	names, count := make([]string, len(groups)), map[string]int{}
	for i, g := range groups {
		name := nameWord(g.Rulebook) + "-" + nameWord(g.Part)
		if len(g.Tags) > 0 {
			name += "-" + nameWords(g.Tags)
		}
		if len(g.Excluded) > 0 {
			name += "-not-" + nameWords(g.Excluded)
		}
		names[i] = name
		count[name]++
	}
	for i, g := range groups {
		if count[names[i]] > 1 {
			sum := digest.Prefixed(fmt.Appendf(nil, "%q %q %q %q", g.Rulebook, g.Part, g.Tags, g.Excluded))
			names[i] += "_" + strings.TrimPrefix(sum, "sha256:")[:8]
		}
	}
	return names
}

// nameWords are the words of a list in a name, joined by "+".
func nameWords(words []string) string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = nameWord(w)
	}
	return strings.Join(out, "+")
}

// nameWord is w in a file's name: lower-case letters, digits, "-" and "." stand
// for themselves and the first ":" is a "-". Every other byte is "_" and its
// two hex digits.
func nameWord(w string) string {
	var out strings.Builder
	colon := false
	for _, c := range []byte(w) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '.':
			out.WriteByte(c)
		case c == ':' && !colon:
			colon = true
			out.WriteByte('-')
		default:
			fmt.Fprintf(&out, "_%02x", c)
		}
	}
	return out.String()
}

// WithChange is text, a line of a file written for agents, and behind it what
// the pin's change says of its rule, where it says anything.
func WithChange(text, changed string) string {
	if changed == "" {
		return text
	}
	return text + " [this project: " + strings.Join(strings.Fields(changed), " ") + "]"
}

// groupOf says which files g's rules are for.
func groupOf(g model.RuleGroup) string {
	of := "For files of the " + g.Part + " part"
	if len(g.Tags) > 0 {
		of = "For files tagged " + strings.Join(g.Tags, " or ")
	}
	if len(g.Excluded) > 0 {
		of += ", but not files tagged " + strings.Join(g.Excluded, " or ")
	}
	return of
}

// ruleFile is the text of g's file: the rules with their pages where they fit
// budget, else without, else as many as fit and a line that counts the rest.
func ruleFile(g model.RuleGroup, field plugin.FilePattern, budget int) (string, error) {
	of := groupOf(g)
	front, err := frontMatter(g.Patterns, field)
	if err != nil {
		return "", err
	}
	head := front +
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
			return text, nil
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
	return text + more(len(all)-n), nil
}

// frontMatter attaches a file to patterns by the harness's field, as a list or
// as one string.
func frontMatter(patterns []string, field plugin.FilePattern) (string, error) {
	out := "---\n" + field.Field + ":"
	if sep := field.Separator; sep != nil {
		apart, err := partable(patterns, *sep)
		if err != nil {
			return "", err
		}
		return out + " " + strconv.Quote(strings.Join(apart, *sep)) + "\n---\n", nil
	}
	for _, p := range patterns {
		out += "\n  - " + strconv.Quote(p)
	}
	return out + "\n---\n", nil
}

// partable are patterns as one string parted by sep can say them: one that
// holds a mark of sep (its comma or semicolon, else its blank), as {a,b} holds
// a comma, gives the patterns its braces stand for, and one that still holds it
// is an error. A harness trims the blanks of sep, so they are no mark beside it.
func partable(patterns []string, sep string) ([]string, error) {
	marks := strings.ReplaceAll(sep, " ", "")
	if marks == "" {
		marks = sep
	}
	var out []string
	for _, p := range patterns {
		each := []string{p}
		if strings.ContainsAny(p, marks) {
			each = expandBraces(p)
			if len(each) == 0 || slices.ContainsFunc(each, func(q string) bool { return strings.ContainsAny(q, marks) }) {
				return nil, fmt.Errorf("the pattern %q cannot be written where %q parts the patterns", p, sep)
			}
		}
		out = append(out, each...)
	}
	return out, nil
}

// mostExpanded is the most patterns one pattern's braces may stand for.
const mostExpanded = 64

// expandBraces are the patterns p stands for by its braces, p itself where it
// has none to expand, and none where they are more than mostExpanded.
func expandBraces(p string) []string {
	var out []string
	for todo := []string{p}; len(todo) > 0; {
		if len(todo)+len(out) > mostExpanded {
			return nil
		}
		q := todo[0]
		todo = todo[1:]
		open, end, commas := braceGroup(q)
		if commas == nil {
			if !slices.Contains(out, q) {
				out = append(out, q)
			}
			continue
		}
		from := open + 1
		for _, to := range append(commas, end) {
			todo = append(todo, q[:open]+q[from:to]+q[end+1:])
			from = to + 1
		}
	}
	return out
}

// braceGroup is the first brace group of p to close that holds a comma of its
// own: where it opens, ends and is parted. A brace in a class or behind a
// backslash is none.
func braceGroup(p string) (open, end int, commas []int) {
	var opens []int
	var parts [][]int
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '\\':
			i++
		case '[':
			i += max(0, strings.IndexByte(p[i:], ']'))
		case '{':
			opens, parts = append(opens, i), append(parts, nil)
		case ',':
			if n := len(parts); n > 0 {
				parts[n-1] = append(parts[n-1], i)
			}
		case '}':
			n := len(opens) - 1
			if n < 0 {
				continue
			}
			if parts[n] != nil {
				return opens[n], i, parts[n]
			}
			opens, parts = opens[:n], parts[:n]
		}
	}
	return 0, 0, nil
}
