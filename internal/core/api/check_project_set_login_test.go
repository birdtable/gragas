package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestALoginInAWordOfAFileSetIsHiddenBehindAnEscape: a rule or a glob of the
// project's files that holds a login is said without it, and one that holds
// none is said with its control character escaped, twice in a not-checked line.
// The address has one slash, since a glob of folders has no empty part.
// Risk: the word is escaped before it is looked at.
func TestALoginInAWordOfAFileSetIsHiddenBehindAnEscape(t *testing.T) {
	t.Parallel()
	const known = "go.errors.1"
	own := func(rule, in string) basedCase {
		return basedCase{layout: &model.ProjectLayout{Format: 1, Sets: []model.FolderSet{{Rule: rule, In: in, Holds: []string{"x"}}}}}
	}
	was := func(rule, in string) basedCase {
		return basedCase{file: basedLayout, base: `{"format":1,"sets":[{"holds":["x"],"in":"` + in + `","rule":"` + rule + `"}]}` + "\n"}
	}
	for claim, c := range map[string]struct {
		of    func(word, inJSON string) basedCase
		lines []string
	}{
		"a rule that is not in force": {func(word, _ string) basedCase { return own(word, "pkg/*") },
			[]string{"gragas layout rules were not checked: %s of the project's layout file is no rule in force here, so its set was not held"}},
		"a glob, in its line and its row": {func(word, _ string) basedCase { return own(known, word) },
			[]string{"gragas layout rules were not checked: go.errors.1: the set of %s held nothing", "go.errors.1 in %s"}},
		"a rule of a set taken out": {func(_, word string) basedCase { return was(word, "pkg/*") },
			[]string{"a file set for %s was taken out or loosened since the merge base; the rule is not in force here now, and whether it was then was not checked"}},
		"a glob of a set taken out": {func(_, word string) basedCase { return was(known, word) },
			[]string{"layout set go.errors.1 %s: go.errors.1 (gragas layout): weaker than at the merge base: the set of %[1]s is gone"}},
		"a rule of a check taken out": {func(_, word string) basedCase {
			return basedCase{file: basedChecks, base: `{"checks":[{"command":"sh run.sh","rule":"` + word + `","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"}
		}, []string{"a check of the project's for %s was taken out since the merge base; the rule is not in force here now, and whether it was then was not checked"}},
	} {
		for word, shown := range map[string]string{
			"https:/someone:\bzq12pw": "(not shown: it may hold a login)",
			"no\bwhere/x":             `no\bwhere/x`,
		} {
			of := c.of(word, strings.ReplaceAll(word, "\b", `\b`))
			of.rules = layoutRule(`[]`)
			said := saidLines(coreapi.MaskedProject(of.checked(t)))
			for _, line := range c.lines {
				if strings.Contains(line, "not checked") {
					line = fmt.Sprintf(line, strings.ReplaceAll(shown, `\`, `\\`))
				} else {
					line = fmt.Sprintf(line, shown)
				}
				if !slices.Contains(said, line) {
					t.Errorf("%s: want %q in %q", claim, line, said)
				}
			}
			if strings.Contains(strings.Join(said, "\n"), "zq12pw") {
				t.Errorf("%s: the login is shown: %q", claim, said)
			}
		}
	}
}

// saidLines is each finding, not-checked line and file set of p.
func saidLines(p model.ProjectCheck) []string {
	var out []string
	for _, f := range p.Findings {
		out = append(out, f.Entity+": "+f.Msg)
	}
	for _, n := range p.NotChecked {
		out = append(out, n.Msg)
	}
	for _, s := range p.FileSets {
		out = append(out, s.Rule+" in "+s.In)
	}
	return out
}
