package proof

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxListBytes is the most a list of module paths may hold.
const MaxListBytes = 1 << 20

// ModuleList is a project's file of module paths, or of the prefixes of some, one a line. A line may be a private name,
// so nothing here says one: a refusal names the file and the number of the line.
type ModuleList struct {
	lines map[string]bool
	order []string
}

// ReadModuleList reads the list that the project's file named name holds.
func ReadModuleList(name string, b []byte) (*ModuleList, error) {
	p := spot{name: name}
	switch {
	case len(b) > MaxListBytes:
		return nil, p.refuse("over 1 MiB")
	case len(b) == 0:
		return nil, p.refuse("holds nothing")
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	seen := make(map[string]bool, len(lines))
	for i, line := range lines {
		p.line = i + 1
		switch {
		case line == "":
			return nil, p.refuse("an empty line")
		case !utf8.ValidString(line) || strings.ContainsFunc(line, notOfAPath):
			return nil, p.refuse("a blank, a *, a backslash or a character that does not print")
		case strings.HasPrefix(line, "/") || strings.HasSuffix(line, "/"):
			return nil, p.refuse("a / at its start or its end")
		case seen[line]:
			return nil, p.refuse("a line that is there already")
		}
		seen[line] = true
	}
	return &ModuleList{seen, lines}, nil
}

// notOfAPath is whether no module's path holds r.
func notOfAPath(r rune) bool { return r == ' ' || r == '*' || r == '\\' || !unicode.IsPrint(r) }

// Len is how many lines the list has; none where there is no list.
func (l *ModuleList) Len() int {
	if l == nil {
		return 0
	}
	return len(l.lines)
}

// Has is whether module is a line of the list.
func (l *ModuleList) Has(module string) bool {
	return l != nil && l.lines[module]
}

// Under is whether module is a line of the list or lies under one: a prefix ends where a part of the path ends, so
// example.org/team takes example.org/team/tool and not example.org/teamwork.
func (l *ModuleList) Under(module string) bool {
	// by the path's own parts, so a long list costs no more than a short one
	for i, r := range module {
		if r == '/' && l.Has(module[:i]) {
			return true
		}
	}
	return l.Has(module)
}

// unmet is each line of the list that no package of pkgs is or lies under, in the file's order.
func (l *ModuleList) unmet(pkgs []string) []string {
	met := map[string]bool{}
	for _, pkg := range pkgs {
		for i, r := range pkg {
			if r == '/' {
				met[pkg[:i]] = true
			}
		}
		met[pkg] = true
	}
	return slices.DeleteFunc(slices.Clone(l.order), func(line string) bool { return met[line] })
}
