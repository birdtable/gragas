package coreapi

// What a project differs on, for the outputs that show it: the pin's lines of
// skip and of change.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pinDifferences are the pin's lines about each rule of book on from's day, as
// from masks them: the skips that stand, then the lines of change.
func pinDifferences(l project.Loaded, book model.Book, from holdsFrom) (func(model.RuleID) []model.RuleDifference, error) {
	skips := project.LineSkips(project.TakeOf(l.Pin, book.Rules), l.Pin.Skips, book.Rules)
	changed, err := changeDifferences(l, book, from)
	if err != nil {
		return nil, err
	}
	words, err := wordedBy(l.PinPath, l.Pin, book, from.date)
	if err != nil {
		return nil, err
	}
	return func(id model.RuleID) []model.RuleDifference {
		out := append(differencesOn(id, skips, from), changed[id]...)
		return append(out, wordDifferences(words[id], from)...)
	}, nil
}

// wordDifferences are the lines that say what of a rule's words k replaces,
// none for a line with no words.
func wordDifferences(k model.PinChange, from holdsFrom) []model.RuleDifference {
	var said []string
	if k.Sentence != "" {
		said = append(said, "sentence to "+k.Sentence)
	}
	if k.ReasonText != "" {
		said = append(said, "reasoning to "+k.ReasonText)
	}
	if k.Examples != nil {
		said = append(said, "examples to "+k.Examples.Good+" and "+k.Examples.Bad)
	}
	out := make([]model.RuleDifference, len(said))
	for i, s := range said {
		out[i] = model.RuleDifference{
			Kind: model.DiffChanged, Path: from.mask("."), Value: from.mask(s),
			Reason: from.mask(k.Reason), Owner: from.mask(k.Owner), ApprovedBy: from.mask(k.ApprovedBy),
		}
	}
	return out
}

// changeDifferences are the pin's lines of change on each rule they count for,
// one for each folder of a line.
func changeDifferences(l project.Loaded, book model.Book, from holdsFrom) (map[model.RuleID][]model.RuleDifference, error) {
	changes, err := changesOf(l.PinPath, l.Pin, book, from.date)
	if err != nil {
		return nil, err
	}
	out := map[model.RuleID][]model.RuleDifference{}
	for id, lines := range project.ChangedRules(changes, book.Rules) {
		for _, c := range lines {
			value, err := valueSaid(c.Line.Value)
			if err != nil {
				return nil, fmt.Errorf("the value the pin's change gives %s cannot be said: %w", c.Key, err)
			}
			folders := slices.Clone(c.Line.In)
			if len(folders) == 0 {
				folders = []string{"."}
			}
			slices.Sort(folders)
			for _, f := range folders {
				out[id] = append(out[id], model.RuleDifference{
					Kind: model.DiffChanged, Path: from.mask(f), Value: from.mask(c.Tool + " " + c.Key + " to " + value),
					Reason: from.mask(c.Line.Reason), Owner: from.mask(c.Line.Owner), ApprovedBy: from.mask(c.Line.ApprovedBy),
				})
			}
		}
	}
	claims, err := project.Claims(l.PinPath, l.Pin.Changes, book.Rules, project.TakeOf(l.Pin, book.Rules), l.Pin.Skips, from.date)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	for _, c := range claims {
		out[c.Rule] = append(out[c.Rule], claimDifferences(c, from.mask, from.claimProofs)...)
	}
	return out, nil
}

// claimDifferences are one claim's line on its rule, one for each folder.
func claimDifferences(c project.Claimed, mask func(string) string, proven map[claimLine]bool) []model.RuleDifference {
	kind := model.DiffClaimed
	if proven[claimLineOf(c)] {
		kind = model.DiffProven
	}
	folders := slices.Clone(c.Line.In)
	if len(folders) == 0 {
		folders = []string{"."}
	}
	slices.Sort(folders)
	out := make([]model.RuleDifference, len(folders))
	for i, f := range folders {
		out[i] = model.RuleDifference{
			Kind: kind, Path: mask(f), Value: mask(c.Line.By.Tool + " " + c.Line.By.Rule),
			Reason: mask(c.Line.Reason), Owner: mask(c.Line.Owner), ApprovedBy: mask(c.Line.ApprovedBy),
		}
	}
	return out
}

// claimsSaid is how a check says the claims: by mask, and which lines have a
// proof that stands.
type claimsSaid struct {
	mask   func(string) string
	proven map[claimLine]bool
}

// of is each line claims has on rule, as said, and whether every one has a proof.
func (as claimsSaid) of(claims []project.Claimed, rule model.RuleID) (said []string, proven bool) {
	proven = true
	for _, c := range claims {
		if c.Rule != rule {
			continue
		}
		proven = proven && as.proven[claimLineOf(c)]
		for _, d := range claimDifferences(c, as.mask, as.proven) {
			said = append(said, d.ChangeSaid())
		}
	}
	return said, proven
}

// claimChecks adds to out what each rule the pin claims is claimed by, proven
// beside each line with a proof that stands, and a row for a claim of a rule
// that is not in force. A rule counts as proven only where every line is.
func claimChecks(l project.Loaded, rules []model.Rule, today string, as claimsSaid, out model.ProjectCheck) (model.ProjectCheck, error) {
	claims, err := project.Claims(l.PinPath, l.Pin.Changes, rules, project.TakeOf(l.Pin, rules), l.Pin.Skips, today)
	if err != nil {
		return out, fmt.Errorf("%w", err)
	}
	for _, r := range rules {
		said, proven := as.of(claims, r.ID)
		switch {
		case len(said) == 0:
		case r.Status == model.Active || r.Status == model.Trial:
			out.Claimed = append(out.Claimed, string(r.ID)+": "+strings.Join(said, "; "))
			if proven {
				out.ClaimedProven++
			}
		default:
			out.Exempt = append(out.Exempt, "claim of "+string(r.ID)+": does nothing, as the rule is not in force")
		}
	}
	return out, nil
}

// valueSaid is a value of a line of change, as JSON writes it.
func valueSaid(value any) (string, error) {
	v, err := link.Canon(value)
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}
	b, err := canon.Encode(v, canon.Canonical)
	return string(b), err
}

// AgentSaid is what the pin's lines of change say of rules, by id, in the
// files written for agents.
type AgentSaid struct {
	// Changed are the settings given other values, and Words the project's own
	// sentence, on one line
	Changed, Words map[string]string
	// say hides what a text of the project may not put in these files, set
	// where the pin has a line of change
	say func(string) string
}

// statement is the statement of the rule id as an agent reads it: the
// project's own sentence in its place where it has one.
func (a AgentSaid) statement(id, statement string) string {
	if w := a.Words[id]; w != "" {
		statement = w + " [this project's words]"
	}
	return project.WithChange(statement, a.Changed[id])
}

// agentChanged is what the files written for agents say of the pin's lines of
// change, hiding the names of the list namesFile names.
func agentChanged(ctx context.Context, owned port.Owned, namesFile string, l project.Loaded, book model.Book, day string) (AgentSaid, error) {
	var out AgentSaid
	if len(l.Pin.Changes) == 0 {
		return out, nil
	}
	names, err := projectNames(ctx, owned, namesFile)
	if err != nil {
		return out, err
	}
	mask := func(s string) string { return textSaid(names, s) }
	out.say = mask
	if out.Changed, err = changedLines(l, book, holdsFrom{date: day, mask: mask}); err != nil {
		return out, err
	}
	words, err := wordedBy(l.PinPath, l.Pin, book, day)
	if err != nil {
		return out, err
	}
	out.Words = make(map[string]string, len(words))
	for id, k := range words {
		if k.Sentence != "" {
			out.Words[string(id)] = mask(strings.Join(strings.Fields(k.Sentence), " "))
		}
	}
	return out, nil
}

// changedLines says, by rule id, what the pin's lines of change say of each
// rule of book on day, as mask has their words said.
func changedLines(l project.Loaded, book model.Book, from holdsFrom) (map[string]string, error) {
	changed, err := changeDifferences(l, book, from)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(changed))
	for id, lines := range changed {
		said := make([]string, len(lines))
		for i, d := range lines {
			said[i] = d.ChangeSaid()
		}
		out[string(id)] = strings.Join(said, "; ")
	}
	return out, nil
}

// changeChecks adds to out a row for each line of the pin's change that does
// nothing, as no rule it counts for is in force, and one for each that gives a
// must rule another value, whoever wrote it, and the claims, as mask has their
// words said.
func changeChecks(l project.Loaded, book model.Book, today string, as claimsSaid, out model.ProjectCheck) (model.ProjectCheck, error) {
	rules := book.Rules
	changes, err := changesOf(l.PinPath, l.Pin, book, today)
	if err != nil {
		return out, err
	}
	if out, err = claimChecks(l, rules, today, as, out); err != nil {
		return out, err
	}
	counted := project.ChangedRules(changes, rules)
	for _, c := range changes {
		var held, must bool
		for _, r := range rules {
			if (r.Status == model.Active || r.Status == model.Trial) && slices.ContainsFunc(counted[r.ID], func(o project.Changed) bool { return o.At == c.At }) {
				held, must = true, must || r.Strength == model.Must
			}
		}
		entity := "change of " + string(c.Rule)
		if !held {
			out.Exempt = append(out.Exempt, entity+": does nothing, as no rule that has the setting is in force")
			continue
		}
		if !must {
			continue
		}
		value, err := valueSaid(c.Line.Value)
		if err != nil {
			return out, err
		}
		place := strings.Join(c.Line.In, ", ")
		if place == "" {
			place = "."
		}
		said := model.RuleDifference{Value: as.mask(c.Tool + " " + c.Key + " to " + value), Path: as.mask(place), Reason: as.mask(c.Line.Reason), Owner: as.mask(c.Line.Owner), ApprovedBy: as.mask(c.Line.ApprovedBy)}
		out.Exempt = append(out.Exempt, entity+": "+said.ChangeSaid())
	}
	return wasChecks(l, rules, as.mask, out)
}
