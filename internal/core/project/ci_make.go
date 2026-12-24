package project

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A target of the root's Makefile is followed where it is .PHONY and stands
// once, in a file that changes neither what make reads nor where it stops.

// A Makefile is read by a closed list of lines: comments, blank lines, a
// plain NAME = value or NAME := value that calls nothing, .PHONY,
// .DEFAULT_GOAL, and plain targets with their recipes. Any other line, and the
// file is not followed.
var (
	variableLine = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\s*:?=(.*)$`)
	goalLine     = regexp.MustCompile(`^\.DEFAULT_GOAL\s*:?=\s*[A-Za-z0-9_./-]*$`)
	ruleStart    = regexp.MustCompile(`^([A-Za-z0-9_./-]+(?:\s+[A-Za-z0-9_./-]+)*)\s*:([A-Za-z0-9_./ \t-]*)(;.*)?$`)
)

type madeRule struct {
	needs, recipe []string
	// lines is how many rules name the target.
	lines int
}

// make follows one target of the root's Makefile.
func (w *callWalk) make(call, target string) bool {
	file, data, err := calledFile(w.read, ".", "GNUmakefile", "makefile", "Makefile")
	if err != nil {
		return w.stop(call, unread(file, err).Error())
	}
	rules, phony, why := w.words.makeRules(string(data))
	if why != "" {
		return w.stop(call, file+" "+why)
	}
	return w.target(call, file, rules, phony, target)
}

// target reads what one target needs and then its recipe. Make stops where a
// line fails, save one with - before it.
func (w *callWalk) target(call, file string, rules map[string]*madeRule, phony []string, name string) bool {
	if w.seen["target "+name] {
		return false
	}
	w.seen["target "+name] = true
	rule, ok := rules[name]
	switch {
	case !ok:
		return w.stop(call, file+" has no target "+name+" written by that name")
	case !slices.Contains(phony, name):
		return w.stop(call, "the target "+name+" in "+file+" is not .PHONY, so a file of its name keeps it from running")
	case rule.lines > 1:
		return w.stop(call, "the target "+name+" stands more than once in "+file)
	}
	for _, n := range rule.needs {
		if _, ok := rules[n]; ok && w.target(call, file, rules, phony, n) {
			return true
		}
	}
	for _, line := range rule.recipe {
		bare := strings.TrimLeft(line, "@+ \t")
		if substitution.MatchString(w.command) && strings.Contains(strings.ReplaceAll(bare, "$$", "$"), w.command) {
			w.stop(call, "a recipe of "+file+" holds the command, and gragas reads its $( ) in a workflow's step or a script alone")
			continue
		}
		if !strings.HasPrefix(bare, "-") && w.reaches(heldText{text: bare}) {
			return true
		}
	}
	return false
}

// makeRules reads a Makefile's rules and its .PHONY names, and why none of
// them is followed.
func (ws Words) makeRules(text string) (rules map[string]*madeRule, phony []string, why string) {
	rules = map[string]*madeRule{}
	var open []*madeRule
	text = strings.ReplaceAll(text, "\r\n", "\n")
	// make joins a line to the next after an odd number of \ alone
	if endsInTwo(text) {
		return nil, nil, "holds a line that ends in two \\, which gragas does not read"
	}
	text = strings.ReplaceAll(text, "\\\n", " ")
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\n")
		if strings.HasPrefix(line, "\t") && len(open) > 0 {
			for _, r := range open {
				r.recipe = append(r.recipe, line[1:])
			}
			continue
		}
		bare, _, _ := strings.Cut(line, "#")
		if bare = strings.TrimSpace(bare); bare == "" {
			continue
		}
		var ok bool
		if open, ok = ws.makeLine(rules, &phony, bare); !ok || strings.HasPrefix(line, "\t") {
			return nil, nil, "holds a line gragas does not read: " + strconv.Quote(bare)
		}
	}
	return rules, phony, ""
}

// endsInTwo is whether a line of text that has a line's end ends in two \ or
// more.
func endsInTwo(text string) bool {
	for line := range strings.Lines(text) {
		body, ended := strings.CutSuffix(line, "\n")
		if ended && len(body)-len(strings.TrimRight(body, `\`)) >= 2 {
			return true
		}
	}
	return false
}

// makeLine reads one line that is no recipe: it adds the rule the line starts
// to rules, or its names to phony, and returns what a recipe line below it
// belongs to. It returns false for a line that is not of the list.
func (ws Words) makeLine(rules map[string]*madeRule, phony *[]string, line string) (open []*madeRule, ok bool) {
	if v := variableLine.FindStringSubmatch(line); v != nil {
		calls := strings.Contains(v[2], "$(") || strings.Contains(v[2], "${")
		return nil, !calls && !slices.Contains(ws.MakeSettings, v[1])
	}
	if goalLine.MatchString(line) {
		return nil, true
	}
	m := ruleStart.FindStringSubmatch(line)
	if m == nil {
		return nil, false
	}
	needs, recipe := strings.Fields(m[2]), strings.TrimPrefix(m[3], ";")
	for name := range strings.FieldsSeq(m[1]) {
		if name == ".PHONY" {
			*phony = append(*phony, needs...)
			continue
		}
		// a name such as .IGNORE or .ONESHELL is a setting of make's
		if len(name) > 1 && name[0] == '.' && name[1] >= 'A' && name[1] <= 'Z' {
			return nil, false
		}
		r := rules[name]
		if r == nil {
			r = &madeRule{}
			rules[name] = r
		}
		r.lines++
		r.needs = append(r.needs, needs...)
		if recipe != "" {
			r.recipe = append(r.recipe, strings.TrimSpace(recipe))
		}
		open = append(open, r)
	}
	return open, true
}
