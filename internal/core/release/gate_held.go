package release

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// The hold of the rules to the history: the rulebook as it is now against the
// merge base's, rule by rule, and each difference accounted for by an entry
// made since. It reads the two books and the history once, never a commit in
// between. A rule added or gone is held, and of a rule its statement,
// strength, status, owner, two dates and replacement. Everything else of the
// rulebook is edited by hand, and validate reads it.

// heldField is one field of a rule the history holds.
type heldField struct {
	// name is the field's name in history.jsonl.
	name string
	// words says an entry records the field by its digest.
	words bool
	of    func(model.Rule) string
}

// heldFields is what the hold reads of a rule, in the order of its findings.
func heldFields() []heldField {
	return []heldField{
		{name: "statement", words: true, of: func(r model.Rule) string { return r.Statement }},
		{name: "strength", words: true, of: func(r model.Rule) string { return string(r.Strength) }},
		{name: "status", of: func(r model.Rule) string { return string(r.Status) }},
		{name: "owner", of: ownerOf},
		{name: "review_by", of: func(r model.Rule) string { return r.ReviewBy }},
		{name: "zero_by", of: func(r model.Rule) string { return r.ZeroBy }},
		{name: "replaced_by", of: func(r model.Rule) string { return string(r.ReplacedBy) }},
	}
}

// ownerOf is who answers for a rule of the tables: the name in its tag of
// dimension owner, the names joined by commas when it has several.
func ownerOf(r model.Rule) string {
	var names []string
	for _, t := range r.Tags {
		if t.Dimension == "owner" {
			names = append(names, strings.TrimPrefix(t.Tag, "owner."))
		}
	}
	slices.Sort(names)
	return strings.Join(names, ",")
}

// unaccounted lists each rule added or gone since the merge base, and each held field
// that differs, that no entry since the merge base accounts for.
func unaccounted(in GateIn, now Chain, since []HistoryEntry) []model.GateFinding {
	if in.NoBase || !in.Tables {
		return nil
	}
	gone := map[model.RuleID]model.Rule{}
	for _, r := range in.Base.Rules {
		gone[r.ID] = r
	}
	of := map[string][]HistoryEntry{}
	for _, e := range since {
		of[e.Entity] = append(of[e.Entity], e)
	}
	l := linksOf(now)
	var out []model.GateFinding
	for _, r := range in.Book.Rules {
		was, had := gone[r.ID]
		delete(gone, r.ID)
		entries := of["rule:"+string(r.ID)]
		if !had && !slices.ContainsFunc(entries, func(e HistoryEntry) bool { return e.Kind == "new" }) {
			out = append(out, unrecorded(r.ID, in.HistoryFile,
				fmt.Sprintf("%s is added since the merge base, and no entry of history.jsonl adds it", r.ID),
				"take its line out of its rule file, then add it with gragas rule new"))
			continue
		}
		for _, f := range heldFields() {
			if f.accounts(l, entries, was, r) {
				continue
			}
			out = append(out, unrecorded(r.ID, in.HistoryFile, f.says(was, r), f.fix(was, r)))
		}
	}
	var missing []model.RuleID
	for id := range gone {
		missing = append(missing, id)
	}
	slices.Sort(missing)
	for _, id := range missing {
		out = append(out, unrecorded(id, in.HistoryFile,
			fmt.Sprintf("%s is gone since the merge base: a rule keeps its line and its id", id),
			"put its line back in its rule file, and take it out of use with gragas rule retire "+string(id)))
	}
	return out
}

// accounts says r holds the field as the entries since the merge base leave
// it, or as the merge base has it when none moved it. Of the entries that
// moved it, one that a later one's chain reaches is superseded; two on two
// branches both stand, and the gate's own finding says they differ.
func (f heldField) accounts(l links, entries []HistoryEntry, was, r model.Rule) bool {
	is := f.of(r)
	var moving []HistoryEntry
	for _, e := range entries {
		if _, ok := left(e, f.name); ok {
			moving = append(moving, e)
		}
	}
	if len(moving) == 0 {
		return is == f.of(was)
	}
	if f.words && is != "" {
		is = digest.Prefixed([]byte(is))
	}
	return slices.ContainsFunc(moving, func(e HistoryEntry) bool {
		to, _ := left(e, f.name)
		return to == is && !slices.ContainsFunc(moving, func(m HistoryEntry) bool { return l.reaches(m, e.Digest) })
	})
}

// left is what e says it did to the field: whether it moved it, and the value
// it left, or for the words of a rule that value's digest. It is the one place
// the hold reads what an entry records.
func left(e HistoryEntry, field string) (to string, moved bool) {
	for _, c := range e.Changed {
		if c.Field == field {
			return string(c.After), true
		}
	}
	var before model.Lifecycle
	if e.Before != nil {
		before = *e.Before
	}
	for _, f := range fieldMoves(before, e.After) {
		if f.name == field && f.was != f.is {
			return f.is, true
		}
	}
	return "", false
}

// says is the finding's sentence. A statement is never quoted.
func (f heldField) says(was, r model.Rule) string {
	if f.name == "statement" {
		return fmt.Sprintf("the statement of %s is not as the entries since the merge base leave it", r.ID)
	}
	return fmt.Sprintf("%s of %s is %s, and no entry since the merge base leaves it so (the merge base has %s)",
		f.name, r.ID, orNone(f.of(r)), orNone(f.of(was)))
}

// fix is the line that mends the field: the value put back, and the command
// that changes it, where one does.
func (f heldField) fix(was, r model.Rule) string {
	back := "put " + f.name + " back in the rule's line as it was"
	flag := map[string]string{"statement": "--statement", "strength": "--strength", "owner": "--rule-owner", "review_by": "--review-by", "zero_by": "--zero-by"}[f.name]
	switch {
	case flag != "":
		to := f.of(r)
		if f.words && f.name == "statement" {
			to = strconv.Quote("<the new sentence>")
		} else if to == "" {
			to = `""`
		}
		return back + ", then change it with gragas rule edit " + string(r.ID) + " " + flag + " " + to
	case f.name == "status" && r.Status == model.Retired && was.Status != "":
		return back + ", then retire the rule with gragas rule retire " + string(r.ID)
	case f.name == "replaced_by" && r.ReplacedBy != "":
		return back + ", then retire the rule with gragas rule retire " + string(r.ID) + " --replaced-by " + string(r.ReplacedBy)
	}
	return back + ": no command moves it there"
}

// unrecorded is one finding of the hold about the rule id.
func unrecorded(id model.RuleID, file, msg, fix string) model.GateFinding {
	f := gateFinding(model.GateUnrecorded, file, 0, "rule:"+string(id), msg, fix)
	f.Rule = id
	return f
}

// withdrawnHeld holds the withdrawn list to the withdraw entries of the
// history: a release the list names that no entry withdraws, and a release an
// entry withdraws that the list no longer names. A withdrawal is never taken
// back.
func withdrawnHeld(in GateIn, now Chain) []model.GateFinding {
	finding := func(entity, msg, fix string) model.GateFinding {
		return gateFinding(model.GateUnrecorded, WithdrawnPath, 0, entity, msg, fix)
	}
	if in.OldList {
		f := finding("withdrawn list", OldWithdrawnPath+" is not read, so what it withdraws is held to no withdraw entry", CarryOldList)
		f.File = OldWithdrawnPath
		return []model.GateFinding{f}
	}
	var list Withdrawn
	if in.WithdrawnList != nil {
		var err error
		if list, err = ParseWithdrawn(in.WithdrawnList); err != nil {
			return []model.GateFinding{finding("withdrawn list",
				"the withdrawn list cannot be read, so it is held to no withdraw entry: "+err.Error(),
				"put "+WithdrawnPath+" back as the merge base has it")}
		}
	}
	entered := map[string]bool{}
	for _, e := range now.Entries {
		if e.Kind == "withdraw" {
			entered[strings.TrimPrefix(e.Entity, "release:")] = true
		}
	}
	var out []model.GateFinding
	for _, w := range list.Entries {
		if !entered[w.Release] {
			out = append(out, finding("release:"+w.Release,
				"release "+w.Release+" is on the withdrawn list, and no entry of history.jsonl withdraws it",
				"take it out of "+WithdrawnPath+`, then withdraw it with gragas withdraw `+w.Release+` --reason "<one sentence>"`))
		}
		delete(entered, w.Release)
	}
	var dropped []string
	for v := range entered {
		dropped = append(dropped, v)
	}
	slices.Sort(dropped)
	for _, v := range dropped {
		out = append(out, finding("release:"+v,
			"release "+v+" has a withdraw entry in history.jsonl, and the withdrawn list no longer names it: a withdrawal is never taken back",
			"put the release's entry back in "+WithdrawnPath))
	}
	return out
}
