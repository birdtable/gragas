package coreapi

// The digest of a release's example pairs, rule by rule, that a line of change
// is held to (spec S39).

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// exampleDigests is a digest of the example pairs of each rule of book that a
// line of lines names, from the release files where of finds them: of the pairs of the
// extension a line of the rule gives examples of, and of all of them where no
// line does. It reads nothing where no line words a rule.
func exampleDigests(p port.Ports, say func(string) string, of examplesOf, book []model.Rule, lines []model.PinChange) (map[model.RuleID]string, error) {
	if !slices.ContainsFunc(lines, project.HasWords) {
		return nil, nil
	}
	exts := map[model.RuleID]string{}
	for _, k := range lines {
		id, ok := ruleNamed(book, k.Rule)
		if !ok {
			continue
		}
		if k.Examples != nil {
			exts[id] = model.ExampleLanguage(k.Examples.Good)
		} else if _, has := exts[id]; !has {
			exts[id] = ""
		}
	}
	var rules []model.Rule
	for _, r := range book {
		if _, ok := exts[r.ID]; ok {
			rules = append(rules, r)
		}
	}
	loaded, err := loadPairs(p, say, of, rules)
	if err != nil {
		return nil, fmt.Errorf("load the proof pairs: %w", err)
	}
	sums := map[model.RuleID]string{}
	for _, pair := range loaded.Pairs {
		if ext := exts[pair.Rule]; ext != "" && model.ExampleLanguage(pair.Good.Name) != ext {
			continue
		}
		sums[pair.Rule] += string(pair.Digest) + "\n"
	}
	out := map[model.RuleID]string{}
	for id, sum := range sums {
		out[id] = digest.Prefixed([]byte(sum))
	}
	return out, nil
}
