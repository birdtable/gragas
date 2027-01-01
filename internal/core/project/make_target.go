package project

import (
	"slices"
	"strings"
)

// MakeTarget reads one target of the root's Makefile: the targets it needs,
// its recipe's lines, and why it is not read. It is as strict as the reading of
// what CI reaches: the target is .PHONY and written once.
func (ws Words) MakeTarget(read func(string) ([]byte, error), name string) (file string, needs, recipe []string, why string) {
	file, data, err := calledFile(read, ".", "GNUmakefile", "makefile", "Makefile")
	if err != nil {
		return "", nil, nil, unread(file, err).Error()
	}
	rules, phony, why := ws.makeRules(string(data))
	if why != "" {
		return file, nil, nil, file + " " + why
	}
	rule, ok := rules[name]
	switch {
	case !ok:
		return file, nil, nil, file + " has no target " + name + " written by that name"
	case !slices.Contains(phony, name):
		return file, nil, nil, "the target " + name + " in " + file + " is not .PHONY, so a file of its name keeps it from running"
	case rule.lines > 1:
		return file, nil, nil, "the target " + name + " stands more than once in " + file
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
	return file, needs, recipe, ""
}
