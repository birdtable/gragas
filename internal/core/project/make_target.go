package project

import (
	"cmp"
	"slices"
	"strings"
)

// MakeTarget reads one target of the root's Makefile: the targets it needs,
// its recipe's lines, and why it is not read. It is as strict as the reading of
// what CI reaches: the target is .PHONY and written once.
func (ws Words) MakeTarget(read func(string) ([]byte, error), name string) (file string, needs, recipe []string, why string) {
	return ws.MakeTargets(read)(name)
}

// MakeTargets is MakeTarget for many targets: the Makefile is read and parsed
// once, at the first of them.
func (ws Words) MakeTargets(read func(string) ([]byte, error)) func(name string) (file string, needs, recipe []string, why string) {
	var file, notRead string
	var rules map[string]*madeRule
	phony := map[string]bool{}
	parsed := false
	parse := func() {
		if parsed {
			return
		}
		parsed = true
		found, data, err := calledFile(read, ".", "GNUmakefile", "makefile", "Makefile")
		if err != nil {
			notRead = unread(found, err).Error()
			return
		}
		made, names, why := ws.makeRules(string(data))
		file, rules = found, made
		// what can be read of a target comes back beside why it is not read whole
		if why != "" {
			notRead = file + " " + why
			rules = ws.looseRules(string(data))
		}
		for _, n := range names {
			phony[n] = true
		}
	}
	return func(name string) (string, []string, []string, string) {
		parse()
		if file == "" {
			return "", nil, nil, notRead
		}
		return oneTarget(file, name, notRead, rules, phony)
	}
}

func oneTarget(file, name, why string, rules map[string]*madeRule, phony map[string]bool) (string, []string, []string, string) {
	var needs, recipe []string
	rule, ok := rules[name]
	switch {
	case !ok:
		return file, nil, nil, cmp.Or(why, file+" has no target "+name+" written by that name")
	case why != "":
	case !phony[name]:
		why = "the target " + name + " in " + file + " is not .PHONY, so a file of its name keeps it from running"
	case rule.lines > 1:
		why = "the target " + name + " stands more than once in " + file
	}
	// a need that is no rule is a file
	for _, n := range rule.needs {
		if _, ok := rules[n]; ok {
			needs = append(needs, n)
		}
	}
	for _, line := range rule.recipe {
		recipe = append(recipe, strings.TrimLeft(line, " \t"))
	}
	return file, needs, recipe, why
}

// looseRules are the rules of a Makefile that holds lines gragas does not read,
// each with the recipe lines below it. A conditional's lines end no recipe.
func (ws Words) looseRules(text string) map[string]*madeRule {
	rules := map[string]*madeRule{}
	var phony []string
	var open []*madeRule
	for line := range strings.Lines(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\\\n", " ")) {
		line = strings.TrimRight(line, "\n")
		if strings.HasPrefix(line, "\t") {
			for _, r := range open {
				r.recipe = append(r.recipe, line[1:])
			}
			continue
		}
		bare, _, _ := strings.Cut(line, "#")
		bare = strings.TrimSpace(bare)
		word, _, _ := strings.Cut(bare, " ")
		if bare == "" || slices.Contains([]string{"ifeq", "ifneq", "ifdef", "ifndef", "else", "endif"}, word) {
			continue
		}
		open, _ = ws.makeLine(rules, &phony, bare)
	}
	return rules
}
