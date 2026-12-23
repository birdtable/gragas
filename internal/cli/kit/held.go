package kit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// HeldBlocks counts and lists the rules the project's own check holds, apart
// from those a tool holds, then names each entry that counts for nothing.
func HeldBlocks(checks []model.HeldRow) []model.Block {
	var held, idle []string
	rules := model.HeldByOwnCheck(checks)
	for _, r := range checks {
		at := WiredAt(r)
		switch {
		case slices.Contains(rules, r.Rule):
			held = append(held, fmt.Sprintf("%s: %s, run by %s", r.Rule, r.Command, at))
		case r.State == model.HeldIsNoEffect:
			idle = append(idle, fmt.Sprintf("%s: the entry for %s has no effect: a tool holds the rule", r.Rule, at))
		}
	}
	var out []model.Block
	if len(held) > 0 {
		out = append(out, model.Heading{Text: "Held by the project's own check (" + model.Plural(len(rules), "rule") + "; the wiring was read, not the result)"}, model.List{Items: held})
	}
	if len(idle) > 0 {
		out = append(out, model.Heading{Text: "Checks with no effect"}, model.List{Items: idle})
	}
	return out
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
