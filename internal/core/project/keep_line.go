package project

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// A WeakLine is one of the project's own lines that is weaker than a rule, as
// the question about it needs it.
type WeakLine struct {
	// Rules are the ids of the rules behind the line's tool entry.
	Rules []model.RuleID
	// Folders are where the line holds, relative to the project's root and
	// slash-separated, "" being the root; none for the whole project.
	Folders []string
}

// Open are the rules of line that no standing skip leaves out on today in every
// folder the line holds in. A line with none is not asked about. skips name
// each rule by its id (SkipsByRuleID).
func (line WeakLine) Open(skips []model.Skip, today string) []model.RuleID {
	var open []model.RuleID
	for _, rule := range line.Rules {
		if len(line.openFolders(rule, skips, today)) > 0 {
			open = append(open, rule)
		}
	}
	return open
}

// openFolders are the folders of line that no standing skip leaves rule out of
// on today, "" standing for the whole project.
func (line WeakLine) openFolders(rule model.RuleID, skips []model.Skip, today string) []string {
	folders := line.Folders
	if len(folders) == 0 {
		folders = []string{""}
	}
	var open []string
	for _, folder := range folders {
		if !slices.ContainsFunc(skips, func(s model.Skip) bool { return SkipMisses(s, rule, folder, today) == "" }) {
			open = append(open, folder)
		}
	}
	return open
}

// Kept are the skips that keep line: one for each open rule, over the folders
// still open for it, so that a folder kept to a day keeps its day. until is the last day, "" for good, which asks
// neither a day nor an owner and takes a reason or none. A field waive would
// refuse is refused in waive's own words, as a *WaiveRefused.
func (line WeakLine) Kept(skips []model.Skip, until, reason, owner, today string) ([]model.Skip, error) {
	if until == "" {
		owner = ""
		if reason != "" {
			if err := SkipField(SkipReason, reason, today); err != nil {
				return nil, err
			}
		}
	} else if err := WaiveFields(model.WaiveRule{Rule: "-", Path: ".", Reason: reason, Owner: owner, Expiry: until}, today); err != nil {
		return nil, err
	}
	var out []model.Skip
	for _, rule := range line.Open(skips, today) {
		// a skip names no root: with no in it covers the whole project
		in := line.openFolders(rule, skips, today)
		if slices.Contains(in, "") {
			in = nil
		}
		out = append(out, model.Skip{Rule: string(rule), In: in, Reason: reason, Until: until, Owner: owner})
	}
	return out, nil
}

// The fields of a skip a person is asked for.
const (
	SkipUntil  = model.SkipUntil
	SkipReason = model.SkipReason
	SkipOwner  = model.SkipOwner
)

// SkipField holds value to what field of a skip holds, as waive does.
func SkipField(field, value, today string) error {
	req := model.WaiveRule{Rule: "-", Path: ".", Reason: "-", Owner: "-", Expiry: today}
	switch field {
	case SkipUntil:
		req.Expiry = value
	case SkipReason:
		req.Reason = value
	case SkipOwner:
		req.Owner = value
	}
	return WaiveFields(req, today)
}

// KeptTo is the last day line stays covered by skips, which have to leave none
// of its rules open: "" for good. Of the days of its rules and folders it is
// the first to pass, as the line is asked about again from then.
func (line WeakLine) KeptTo(skips []model.Skip, today string) string {
	folders := line.Folders
	if len(folders) == 0 {
		folders = []string{""}
	}
	first := ""
	for _, rule := range line.Rules {
		for _, folder := range folders {
			if day := lastDay(skips, rule, folder, today); day != "" && (first == "" || day < first) {
				first = day
			}
		}
	}
	return first
}

// lastDay is the latest until of the skips that leave rule out of folder on
// today, "" where one of them has none.
func lastDay(skips []model.Skip, rule model.RuleID, folder, today string) string {
	last := ""
	for _, s := range skips {
		if SkipMisses(s, rule, folder, today) != "" {
			continue
		}
		if s.Until == "" {
			return ""
		}
		last = max(last, s.Until)
	}
	return last
}
