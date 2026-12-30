package format

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// PartDimension is the dimension of the tags that name a rulebook's parts.
const PartDimension = "part"

// NoPart is whether id's first word is a part none of parts names. A rulebook
// that names no part holds no rule to one.
func NoPart(id model.RuleID, parts []string) (part string, none bool) {
	part, _, _ = strings.Cut(string(id), ".")
	return part, len(parts) > 0 && !slices.Contains(parts, part)
}

// placed is a finding in file for each rule of a part no tag names: a rule
// applies by the first word of its id, so such a rule applies to no project.
func placed(file string, rules []model.Rule, v model.Vocabulary) []Finding {
	var parts []string
	for _, t := range v.Tags {
		if t.Dimension == PartDimension {
			parts = append(parts, t.ID)
		}
	}
	var out []Finding
	for i := range rules {
		if part, none := NoPart(rules[i].ID, parts); none {
			out = append(out, Finding{File: file, Msg: fmt.Sprintf("rule %s is of the part %q, which no part tag names, so it applies to no project: give it a part of tags.jsonl", rules[i].ID, part)})
		}
	}
	return out
}

// unread is a finding in file for each place whose example cannot be read: a
// check and a proof fill the place with nothing, and say nothing of it.
func unread(file string, places []model.Place) []Finding {
	var out []Finding
	for _, p := range places {
		if p.OwnGroups && p.Shape != "sets" {
			out = append(out, Finding{File: file, Msg: fmt.Sprintf("the place %s takes groups of the project's own and is no set of groups", p.ID)})
		}
		// one is held to all the values of a whole set together
		if p.OwnGroups && p.One {
			out = append(out, Finding{File: file, Msg: fmt.Sprintf("the place %s takes groups of the project's own and one value", p.ID)})
		}
		if p.Example == "" {
			continue
		}
		if _, err := canon.Decode([]byte(p.Example)); err != nil {
			out = append(out, Finding{File: file, Msg: fmt.Sprintf("the example of the place %s cannot be read: %v", p.ID, err)})
		}
	}
	return out
}
