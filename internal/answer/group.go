package answer

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// FileRule is one row of the standard query "the rules for these files": a
// rule that applies to a path through one scope that held, with that scope's
// reason. A rule that holds through two scopes is two rows.
type FileRule struct {
	Path        string
	Rule        string   // the rule's id
	Text        string   // the rule's line
	Extra       []Column // the extra columns the query named, such as a long reasoning; none unless named
	Scope       string   // the scope that held
	Level       Level    // per file or per package, derived from the scope's matchers by the caller
	Description string   // the scope's reason in plain words
	Tags        []string // the scope's required tags
	// Proposed marks a rule that is not in force: it is grouped apart from the
	// scope's other rules, in a group that says so.
	Proposed bool
	Except   []Exemption // the rule's exemptions by path, which leave it in force elsewhere
}

// Grouped is the answer to "the rules for these files": one group per scope
// that held, over every path asked, and the asked paths the project's tree
// does not have.
type Grouped struct {
	Groups []Group
	// Asked is how many distinct paths were asked.
	Asked int
	// Unknown is the asked paths with no file in the project's tree, sorted.
	// No scope could be judged for them, so the answer says neither that a
	// rule applies to them nor that none does.
	Unknown []string
	// Hidden is how many proposed rules apply to the paths and are not among
	// the rows, because the ask did not include them.
	Hidden int
}

// ErrBadAsk is the refusal of an ask that names no path, an empty path, or a
// known path it did not ask.
var ErrBadAsk = errors.New("answer: the ask is refused")

// ErrBadRow is the refusal of a row that lacks a field, is outside the ask, or
// contradicts another row. Rows are refused, never merged or dropped.
var ErrBadRow = errors.New("answer: a row is refused")

// ByScope turns the rows into one group per scope that held. asked is the
// paths the caller asked about, and known is those of them the project's tree
// has as files. A rule appears under every scope that held for it, once in
// each however many paths it held for. Groups and their rows are sorted by id,
// so the order the store gave the rows never shows; Text and JSON print
// file-level groups first.
func ByScope(rows []FileRule, asked, known []string) (Grouped, error) {
	askedSet, err := pathSet(asked, nil)
	if err != nil {
		return Grouped{}, err
	}
	knownSet, err := pathSet(known, askedSet)
	if err != nil {
		return Grouped{}, err
	}
	out := Grouped{Asked: len(askedSet)}
	for p := range askedSet {
		if !knownSet[p] {
			out.Unknown = append(out.Unknown, p)
		}
	}
	slices.Sort(out.Unknown)

	gr := grouper{groups: map[string]*Group{}, inGroup: map[string]map[string]bool{}, rules: map[string]Row{}}
	for i, r := range rows {
		if err := checkRow(r, askedSet, knownSet); err != nil {
			return Grouped{}, fmt.Errorf("%w: row %d: %w", ErrBadRow, i+1, err)
		}
		if err := gr.add(r); err != nil {
			return Grouped{}, fmt.Errorf("%w: row %d: %w", ErrBadRow, i+1, err)
		}
	}
	for _, g := range gr.groups {
		slices.SortFunc(g.Rows, func(a, b Row) int { return strings.Compare(a.ID, b.ID) })
		out.Groups = append(out.Groups, *g)
	}
	slices.SortFunc(out.Groups, func(a, b Group) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}

// grouper is the groups made so far: each scope's group, the rules already in
// it, and each rule's row as first seen.
type grouper struct {
	groups  map[string]*Group
	inGroup map[string]map[string]bool
	rules   map[string]Row
}

// add puts a checked row's rule in its scope's group, refusing a row that
// contradicts an earlier one on the rule or on the scope.
func (gr grouper) add(r FileRule) error {
	row := Row{ID: r.Rule, Text: r.Text, Extra: slices.Clone(r.Extra), Except: slices.Clone(r.Except)}
	if err := checkColumns(row); err != nil {
		return err
	}
	if seen, ok := gr.rules[r.Rule]; ok && (seen.Text != row.Text || !slices.Equal(seen.Extra, row.Extra) || !slices.Equal(seen.Except, row.Except)) {
		return fmt.Errorf("the rule %q has a second text, value of a column or exemption", r.Rule)
	}
	gr.rules[r.Rule] = row
	tags := slices.Clone(r.Tags)
	slices.Sort(tags)
	id, description := r.Scope, r.Description
	if r.Proposed {
		id, description = "proposed:"+r.Scope, "proposed, not in force: "+r.Description
	}
	g, ok := gr.groups[id]
	if !ok {
		g = &Group{ID: id, Description: description, Level: r.Level, Tags: tags}
		gr.groups[id] = g
		gr.inGroup[id] = map[string]bool{}
	} else if g.Description != description || g.Level != r.Level || !slices.Equal(g.Tags, tags) {
		return fmt.Errorf("the scope %q has a second description, level or tags", r.Scope)
	}
	if !gr.inGroup[id][r.Rule] {
		gr.inGroup[id][r.Rule] = true
		g.Rows = append(g.Rows, row)
	}
	return nil
}

// pathSet is the paths as a set, refusing an empty one and, when within is
// given, one outside it.
func pathSet(paths []string, within map[string]bool) (map[string]bool, error) {
	set := map[string]bool{}
	for _, p := range paths {
		switch {
		case p == "":
			return nil, fmt.Errorf("%w: an empty path", ErrBadAsk)
		case control(p, ""):
			return nil, fmt.Errorf("%w: the path %q holds a control character, so it could print a line of its own", ErrBadAsk, p)
		case within != nil && !within[p]:
			return nil, fmt.Errorf("%w: the path %q is known but was not asked", ErrBadAsk, p)
		}
		set[p] = true
	}
	if within == nil && len(set) == 0 {
		return nil, fmt.Errorf("%w: no path is asked", ErrBadAsk)
	}
	return set, nil
}

// checkRow is why one row cannot be grouped, or nil.
func checkRow(r FileRule, asked, known map[string]bool) error {
	switch {
	case r.Path == "", r.Rule == "", r.Scope == "":
		return errors.New("a path, a rule and a scope are each required")
	case r.Description == "":
		return fmt.Errorf("the scope %q has no description, so its group would have no reason", r.Scope)
	case r.Level != File && r.Level != Package:
		return fmt.Errorf("the scope %q has level %d, neither file nor package", r.Scope, int(r.Level))
	case !asked[r.Path]:
		return fmt.Errorf("the path %q was not asked", r.Path)
	case !known[r.Path]:
		return fmt.Errorf("the path %q has rules but is not in the project's tree", r.Path)
	}
	for i, t := range r.Tags {
		if t == "" || slices.Contains(r.Tags[:i], t) {
			return fmt.Errorf("the scope %q has an empty or repeated tag", r.Scope)
		}
	}
	return nil
}

// Text is the grouped answer as text: the groups as Text gives them, then a
// line when no rule applies to the paths understood, a line naming the paths
// in no package that declares a part and a line naming the paths not understood. Those lines count against the guard.
func (g Grouped) Text(o Options) (string, error) {
	tail := g.textTail()
	o.reserve = Estimate(tail)
	body, err := Text(g.Groups, o)
	if err != nil {
		return "", err
	}
	return body + tail, nil
}

// JSON is the grouped answer as one document: the document JSON gives, with
// "nothing_applies": true when no rule applies to the paths understood, and
// "not_understood", the paths not understood, when there are any. They count
// against the guard.
func (g Grouped) JSON(o Options) ([]byte, error) {
	tail := g.jsonTail()
	o.reserve = Estimate(tail)
	body, err := JSON(g.Groups, o)
	if err != nil {
		return nil, err
	}
	// JSON's document always ends in "}\n": the keys go in before its close
	doc := slices.Clone(body[:len(body)-2])
	doc = append(doc, tail...)
	return append(doc, "}\n"...), nil
}

// nothingApplies is whether some asked path was understood and no scope held
// for any of them.
func (g Grouped) nothingApplies() bool {
	return len(g.Groups) == 0 && g.Asked > len(g.Unknown)
}

func (g Grouped) textTail() string {
	var b strings.Builder
	if n := g.Asked - len(g.Unknown); g.nothingApplies() && g.Hidden > 0 {
		fmt.Fprintf(&b, "no rule in force applies to the %d paths understood\n", n)
	} else if g.nothingApplies() {
		fmt.Fprintf(&b, "nothing applies: no scope held for the %d paths understood\n", n)
	}
	if len(g.Unknown) > 0 {
		fmt.Fprintf(&b, "not understood, so not judged (not in the project's tree): %s\n", strings.Join(g.Unknown, ", "))
	}
	if g.Hidden > 0 {
		noun := "rules"
		if g.Hidden == 1 {
			noun = "rule"
		}
		fmt.Fprintf(&b, "%d proposed %s not shown: ask with --all\n", g.Hidden, noun)
	}
	return b.String()
}

func (g Grouped) jsonTail() string {
	var b strings.Builder
	if g.nothingApplies() {
		b.WriteString(`,"nothing_applies":true`)
	}
	if len(g.Unknown) > 0 {
		b.WriteString(`,"not_understood":`)
		b.Write(enc(g.Unknown))
	}
	if g.Hidden > 0 {
		fmt.Fprintf(&b, `,"proposed_not_shown":%d`, g.Hidden)
	}
	return b.String()
}
