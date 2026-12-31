package kit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// HeldBlocks counts and lists the rules the project's own check holds, apart
// from those a tool holds, then names each entry that counts for nothing, and
// each that is not known to count, with why.
func HeldBlocks(checks []model.HeldRow) []model.Block {
	var held, idle, unknown []string
	rules := model.HeldByOwnCheck(checks)
	for _, r := range checks {
		at := WiredAt(r)
		switch {
		case slices.Contains(rules, r.Rule):
			held = append(held, fmt.Sprintf("%s: %s, run by %s", r.Rule, r.Command, at)+ByWord(r))
		case r.State == model.HeldIsNoEffect:
			idle = append(idle, fmt.Sprintf("%s: the entry for %s has no effect: a tool holds the rule", r.Rule, at))
		case r.State == model.HeldIsNotKnown:
			unknown = append(unknown, fmt.Sprintf("%s: %s, run by %s: %s", r.Rule, r.Command, at, r.Why))
		}
	}
	var out []model.Block
	if len(held) > 0 {
		out = append(out, model.Heading{Text: "Held by the project's own check (" + model.Plural(len(rules), "rule") + "; the wiring was read, not the result)"}, model.List{Items: held})
	}
	if len(idle) > 0 {
		out = append(out, model.Heading{Text: "Checks with no effect"}, model.List{Items: idle})
	}
	if len(unknown) > 0 {
		out = append(out, model.Heading{Text: "Checks not known to count"}, model.List{Items: unknown})
	}
	return out
}

// ByWord is what is said after an entry that asks for no recorded run, where
// its rule is shown by one; empty for any other.
func ByWord(r model.HeldRow) string {
	if !r.WordAlone {
		return ""
	}
	return "; the entry asks for no recorded run, so the project's word alone holds the rule"
}

// WiredAt is where a row's command is run from.
func WiredAt(r model.HeldRow) string {
	if strings.HasPrefix(r.File, ".github/workflows/") {
		return "job " + r.Name + " of " + r.File
	}
	if r.Name != "" {
		return r.Name + " in " + r.File
	}
	return r.File
}
