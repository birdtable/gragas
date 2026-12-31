package project

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pinedit"
)

// LineMove is a place that names a rule by an id it had before: a line of a
// pin, which the upgrade writes under To, or a comment in the code, which it
// only names.
type LineMove struct {
	// File is the pin or the file of code, from the repository's root.
	File string
	// What is the pin's list, "skip", "take", "change" or "level", or "comment".
	What string
	// At is the line's place in that list, and Line its line in File.
	At, Line int
	// Entry is, for a take of the project's pin, its entry of rulebooks counted
	// from 1, and 0 for every other line. Rulebook is that entry's name where it
	// is a later one, whose take writes the ids without it.
	Entry    int
	Rulebook string
	Was      string
	To       model.RuleID
}

// oldNames is each old id of rules, to the rule's id.
func oldNames(rules []model.Rule) map[string]model.RuleID {
	now := indexRules(rules)
	out := map[string]model.RuleID{}
	for a, r := range now.byAlias {
		if now.byID[a] == nil {
			out[string(a)] = r.ID
		}
	}
	return out
}

// LineMoves are the lines of the pins that name a rule of rules by an old id.
// own is the project's pin, whose skips SkipMoves re-keys.
func LineMoves(rules []model.Rule, own string, pins []PackagePin) []LineMove {
	old := oldNames(rules)
	var out []LineMove
	for _, p := range pins {
		add := func(what string, at, line int, name string) {
			if to, ok := old[name]; ok {
				out = append(out, LineMove{File: p.Path, What: what, At: at, Line: line, Was: name, To: to})
			}
		}
		if p.Path != own {
			for i, s := range p.Pin.Skips {
				add("skip", i, s.Line, s.Rule)
			}
		}
		out = append(out, takeMoves(rules, p)...)
		for i, c := range p.Pin.Changes {
			add("change", i, c.Line, c.Rule)
		}
		for i, k := range p.Pin.Levels {
			if name, ok := strings.CutPrefix(k.For, "rule:"); ok {
				add("level", i, k.Line, name)
			}
		}
	}
	return out
}

// takeMoves are the lines of take of p that name a rule of rules by an old id.
// A package's are its own; the project's stand in the entries of its rulebooks,
// each of which writes the ids of its rulebook as that one does.
func takeMoves(rules []model.Rule, p PackagePin) []LineMove {
	var out []LineMove
	add := func(takes []model.Take, old map[string]model.RuleID, entry int, rulebook string) {
		for i, t := range takes {
			if to, ok := old[t.Rule]; ok {
				out = append(out, LineMove{File: p.Path, What: "take", At: i, Line: t.Line, Entry: entry, Rulebook: rulebook, Was: t.Rule, To: to})
			}
		}
	}
	switch {
	case p.Pin.Rulebook == "":
		add(p.Pin.Take, oldNames(rules), 0, "")
	case len(p.Pin.More) == 0:
		add(p.Pin.Take, oldNames(rules), 1, "")
	default:
		for i, e := range p.Pin.Entries() {
			later := ""
			if i > 0 {
				later = e.Rulebook
			}
			add(e.Take, oldNames(entryRules(p.Pin, rules, e.Rulebook)), i+1, later)
		}
	}
	return out
}

// entryRules are the rules of the rulebook name among those of the pin's join,
// under the ids that rulebook writes.
func entryRules(pin model.Pin, rules []model.Rule, name string) []model.Rule {
	var out []model.Rule
	for _, r := range rules {
		if !ofRulebook(pin, r, name) {
			continue
		}
		r.ID, r.Aliases = model.RuleID(bareID(r.ID)), slices.Clone(r.Aliases)
		for i, a := range r.Aliases {
			r.Aliases[i] = model.RuleID(bareID(a))
		}
		out = append(out, r)
	}
	return out
}

// CommentMoves are the words of the comments that are an old id of a rule of
// rules.
func CommentMoves(rules []model.Rule, file string, line int, text string) []LineMove {
	old := oldNames(rules)
	var out []LineMove
	apart := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '_' && r != '-'
	}
	for _, word := range strings.FieldsFunc(text, apart) {
		word = strings.Trim(word, ".-")
		if to, ok := old[word]; ok && !slices.ContainsFunc(out, func(m LineMove) bool { return m.Was == word }) {
			out = append(out, LineMove{File: file, What: "comment", Line: line, Was: word, To: to})
		}
	}
	return out
}

// said is the plan's line on m, in release to.
func (m LineMove) said(to string, say func(string) string) string {
	where := "the " + m.What + " on line " + strconv.Itoa(m.Line) + " of " + SaidBy("/", m.File, say)
	out := where + " names " + say(m.Was) + ", which is " + say(string(m.To)) + " in " + say(to)
	if m.What == "comment" {
		out += ": write the new id there, the upgrade leaves code as it is"
	}
	return out
}

// RekeyLines is the pin was, the file at file, with the rule of each of its
// lines of moves changed, and every other byte as it was.
func RekeyLines(file string, was []byte, moves []LineMove) ([]byte, error) {
	for _, m := range moves {
		if m.File != file || m.What == "comment" {
			continue
		}
		member, held, is := "rule", m.Was, string(m.To)
		if m.What == "level" {
			member, held, is = "for", "rule:"+held, "rule:"+is
		}
		list := "/" + m.What
		if m.Entry > 0 {
			list = "/rulebooks/" + strconv.Itoa(m.Entry-1) + list
		}
		if !lineHolds(was, list, m.At, member, held) {
			return nil, &FileError{finding(file, m.Line,
				"%s %d no longer holds %s, so it is not re-keyed: run the command again", m.What, m.At+1, held)}
		}
		out, err := pinedit.Set(was, list+"/"+strconv.Itoa(m.At), member, []byte(ordered.JSON(is, -1)), readsAsJSON)
		if err != nil {
			return nil, fmt.Errorf("re-key a %s: %w", m.What, err)
		}
		was = out
	}
	return pinFits(was)
}

// lineHolds says whether the element at place at of the list of the pin data,
// named by its pointer, holds value as member.
func lineHolds(data []byte, list string, at int, member, value string) bool {
	doc, _, err := pinJSON(data)
	if err != nil {
		return false
	}
	for step := range strings.SplitSeq(strings.TrimPrefix(list, "/"), "/") {
		switch held := doc.(type) {
		case *ordered.Map:
			doc = held.Val(step)
		case []any:
			i, err := strconv.Atoi(step)
			if err != nil || i >= len(held) {
				return false
			}
			doc = held[i]
		}
	}
	lines, ok := doc.([]any)
	if !ok || at >= len(lines) {
		return false
	}
	line, ok := lines[at].(*ordered.Map)
	return ok && line.Str(member) == value
}
