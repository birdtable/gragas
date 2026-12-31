package coreapi

// What explain says of a rule where a rulebook stands on a base (docs/spec.md
// S4): the rulebook the rule comes from, what each rulebook on the way changed
// or left out, and why. A project reads the rows of the release's
// differences.json; a rulebook's own folder reads the rows a release of it
// would hold. Every line of a base is made here, so what is shown of a private
// rulebook can be held back in one place.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// baseSay is a word of a base as a screen may say it: each login and listed
// name hidden, then escaped and cut as a line of change is.
func baseSay(names *format.Names) func(string) string {
	return func(word string) string { return model.CutShown(textSaid(names, word)) }
}

// rowsShown are rows as l's project is shown them. Where it is not shown the
// texts of book, no row keeps its reason, and a word or a value of a row that
// is more than a name, a number or a truth is held back.
func rowsShown(l project.Loaded, book model.Book, rows []differenceRow) []differenceRow {
	if !textsHeld(l, book) {
		return rows
	}
	value := func(v any) any {
		if model.PlainValue(v) {
			return v
		}
		return model.HeldText
	}
	word := func(s string) string {
		if model.PlainName(s) {
			return s
		}
		return model.HeldText
	}
	out := slices.Clone(rows)
	for i, r := range out {
		out[i].Reason, out[i].Tool, out[i].Key = "", word(r.Tool), word(r.Key)
		out[i].Was, out[i].Is, out[i].ProvenAt = value(r.Was), value(r.Is), value(r.ProvenAt)
	}
	return out
}

// changedByBase are the lines of the rows that changed the rule id, the lowest
// rulebook first, then one for each setting whose examples were not proven at
// the value of the last rulebook that changed it. It says whose value that is,
// not that it is in force: a project's own change line may set another.
func changedByBase(rows []differenceRow, id model.RuleID, say func(string) string) ([]string, error) {
	var out []string
	last := map[baseSetting]differenceRow{}
	var settings []baseSetting // in the order first changed
	for _, r := range rows {
		if model.RuleID(r.Rule) != id || r.Kind != project.DiffValue && r.Kind != project.DiffLevel {
			continue
		}
		if r.Kind == project.DiffValue {
			at := baseSetting{id, r.Tool, r.Key}
			if _, seen := last[at]; !seen {
				settings = append(settings, at)
			}
			last[at] = r
		}
		line, err := changeLine(r, say)
		if err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	for _, at := range settings {
		r := last[at]
		if r.ProvenAt == nil {
			continue
		}
		proven, err := baseValueSaid(r.ProvenAt, say)
		if err != nil {
			return nil, err
		}
		is, err := baseValueSaid(r.Is, say)
		if err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("the examples of %s %s were proven at %s, not at %s, the value of the rulebook %s", say(at.tool), say(at.key), proven, is, say(r.Rulebook)))
	}
	return out, nil
}

// changeLine is the line of the row of a changed level or value.
func changeLine(r differenceRow, say func(string) string) (string, error) {
	what, said := "the level", baseLevelSaid
	if r.Kind == project.DiffValue {
		what, said = say(r.Tool)+" "+say(r.Key), baseValueSaid
	}
	line := say(r.Rulebook) + " changed " + what
	if r.Was != nil {
		was, err := said(r.Was, say)
		if err != nil {
			return "", err
		}
		line += " from " + was
	}
	is, err := said(r.Is, say)
	if err != nil {
		return "", err
	}
	line += " to " + is
	if r.Reason != "" {
		line += " because " + say(r.Reason)
	}
	return line, nil
}

// baseLevelSaid is a level of a row as it is said: the word itself, as a
// rulebook's own folder and a release both hold it, and where it is empty, no
// layer below having set one, that the rule's checks gave it.
func baseLevelSaid(level any, say func(string) string) (string, error) {
	word := fmt.Sprint(level)
	if word == "" {
		return "that of its checks", nil
	}
	return say(word), nil
}

// baseValueSaid is a value of a row as it is said.
func baseValueSaid(value any, say func(string) string) (string, error) {
	text, err := valueSaid(value)
	if err != nil {
		return "", fmt.Errorf("say a value of %s: %w", folderDifferences, err)
	}
	return say(text), nil
}

// leftOutByBase is the line of the row that left the rule id out, "" for none.
func leftOutByBase(rows []differenceRow, id model.RuleID, say func(string) string) string {
	for _, r := range rows {
		if model.RuleID(r.Rule) != id {
			continue
		}
		switch r.Kind {
		case project.DiffLeftOut:
			line := "left out by " + say(r.Rulebook)
			if r.Reason != "" {
				line += " because " + say(r.Reason)
			}
			return line
		case project.DiffNotTaken:
			return "not taken from its base by " + say(r.Rulebook)
		}
	}
	return ""
}

// comesFrom is the line of a rule born in the base from, none for "".
func comesFrom(from string, say func(string) string) []string {
	if from == "" {
		return nil
	}
	return []string{"comes from the rulebook " + say(from)}
}

// releaseDifferences are the rows of differences.json of the release the
// project is read at, held to the lock's digests; none where it holds none.
func (r *projectRead) releaseDifferences() ([]differenceRow, error) {
	held, refused := heldRulebook(r.p, r.l)
	data, err := held.Tree.Read(r.l.Rulebook, folderDifferences)
	if x := refused(); x != nil {
		return nil, x
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s of the release: %w", folderDifferences, err)
	}
	return differencesIn(data)
}

// differencesIn are the rows that data, a differences.json, holds.
func differencesIn(data []byte) ([]differenceRow, error) {
	var file differences
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("read %s of the release: %w", folderDifferences, err)
	}
	return file.Differences, nil
}

// baseOfRule are the lines of the project's rule id on its base, none for a
// rule of no base.
func (r *projectRead) baseOfRule(id model.RuleID) ([]string, error) {
	of, local := r.releaseWriting(id)
	rows, err := of.releaseDifferences()
	if err != nil {
		return nil, err
	}
	book, err := r.book()
	if err != nil {
		return nil, err
	}
	rows = rowsShown(r.l, book, rows)
	say := baseSay(r.names)
	var out []string
	for _, rule := range book.Rules {
		if rule.ID == id {
			out = comesFrom(rule.From, say)
		}
	}
	changed, err := changedByBase(rows, local, say)
	if err != nil {
		return nil, err
	}
	return append(out, changed...), nil
}

// saysLeftOut makes out the answer for a rule left out, and says whether it did.
func (r *projectRead) saysLeftOut(asked []string, out *model.ProjectExplained) (bool, error) {
	if len(asked) != 1 {
		return false, nil
	}
	line, err := r.leftOutInProject(asked[0])
	if line != "" {
		out.Subject, out.LeftOut = model.SubjectRule, line
	}
	return line != "", err
}

// leftOutInProject is the line of the rule id where a rulebook on the way to
// one of the pin's left it out, "" for none.
func (r *projectRead) leftOutInProject(id string) (string, error) {
	if len(r.rowsOf(id)) > 0 || !ruleIDForm(id) {
		return "", nil
	}
	of, local := r.releaseWriting(model.RuleID(id))
	rows, err := of.releaseDifferences()
	if err != nil {
		return "", err
	}
	book, err := r.book()
	if err != nil {
		return "", err
	}
	return leftOutByBase(rowsShown(r.l, book, rows), local, baseSay(r.names)), nil
}

// basedRulebook is what explain reads of the rulebook at root: the listing over
// its base where it names one, with the rows a release of it would hold.
type basedRulebook struct {
	listing
	// based is whether the rulebook names a base, changed anywhere or not.
	based bool
	rows  []differenceRow
	say   func(string) string
}

// basedHere is rulebookHere over the base of the rulebook at root.
func basedHere(ctx context.Context, p port.Ports, root model.Root, ask ExplainAsk) (basedRulebook, error) {
	based, taken, err := onBase(ctx, p, ask.Releases, root)
	if err != nil {
		return basedRulebook{}, err
	}
	l, err := rulebookHere(ctx, based, root, true, ask.Contracts, ask.Say)
	if err != nil {
		return basedRulebook{}, err
	}
	out := basedRulebook{listing: l, based: taken.own != "", rows: taken.differ}
	if !out.based {
		return out, nil
	}
	names, err := projectNames(ctx, p.Owned, ask.NamesFile)
	if err != nil {
		return basedRulebook{}, err
	}
	out.say = baseSay(names)
	if len(out.rows) == 0 {
		return out, nil
	}
	aged, err := agedCells(ctx, based, root, l.rep, l.cells)
	if err != nil {
		return basedRulebook{}, err
	}
	for i, r := range out.rows {
		if r.Rulebook == taken.own && r.Kind == project.DiffValue {
			out.rows[i].ProvenAt = aged.atBase[baseSetting{model.RuleID(r.Rule), r.Tool, r.Key}]
		}
	}
	return out, nil
}

// withBase gives each rule of e its lines on the base.
func (b basedRulebook) withBase(e model.Explained) (model.Explained, error) {
	if !b.based {
		return e, nil
	}
	for i, er := range e.Rules {
		var lines []string
		for _, rule := range b.book.Rules {
			if rule.ID == er.Rule {
				lines = comesFrom(rule.From, b.say)
			}
		}
		changed, err := changedByBase(b.rows, er.Rule, b.say)
		if err != nil {
			return model.Explained{}, err
		}
		e.Rules[i].Base = append(lines, changed...)
	}
	return e, nil
}

// leftOut is the answer for asked, a rule no rulebook here holds, where a
// rulebook on the way left it out; "" for none.
func (b basedRulebook) leftOut(asked string) string {
	if len(b.rows) == 0 {
		return ""
	}
	line := leftOutByBase(b.rows, model.RuleID(asked), b.say)
	if line == "" {
		return ""
	}
	return sayNoLogin(asked) + " was " + line
}
