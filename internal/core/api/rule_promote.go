package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
)

// decisionRuleFiles are the rules files that hold a rule standing on a
// decision, one to a line: the files a decision plan may change. The second
// value says where each such rule lives, "<id> <file>" to a line.
func decisionRuleFiles(l format.Loaded) (files, sites string) {
	var list, at []string
	for _, r := range l.Book.Rules {
		if r.Reasoning == nil || r.Reasoning.Decision == "" {
			continue
		}
		if f, err := format.RuleFile(l, string(r.ID)); err == nil {
			at = append(at, string(r.ID)+" "+f)
			if !slices.Contains(list, f) {
				list = append(list, f)
			}
		}
	}
	return strings.Join(list, "\n"), strings.Join(at, "\n")
}
