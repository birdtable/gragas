// Package answer is the size guard of gragas's answers: groups of rows in,
// text or one JSON document out, cut to a token limit without losing the
// reasons. A group is one scope that held (its id, its description, its
// required tags and its rules); a row is one rule. A cut answer lists every
// group with its description and count, then the rows that fit, file-level
// groups first, then says how many it showed of how many, why, and the exact
// command that gives the next rows. ByScope makes the groups from the rows of
// the standard query, one row per rule and scope that held, and says when
// nothing applies or a path was not understood. It reads no file, runs nothing and
// imports nothing of gragas's: the caller hands the groups in and the
// command's words for "the next rows" in.
package answer

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// DefaultLimit is the size guard when no rulebook, project or flag sets one,
// in tokens.
const DefaultLimit = 4000

// Level is how a scope was decided: by the file's own path or by the package
// the file is in. It is derived from the scope's matchers by the caller.
type Level int

const (
	// File is a scope decided per file. Its groups come first.
	File Level = iota
	// Package is a scope decided per package.
	Package
)

// String is the word a level goes by in text and in JSON.
func (l Level) String() string {
	if l == File {
		return "file"
	}
	return "package"
}

// Row is one rule of a group: its id and the text of its line, then the
// extra columns the query named, in the query's order. A long column, such as
// a rule's reasoning, is shown only when the query names it.
type Row struct {
	ID     string
	Text   string
	Extra  []Column
	Except []Exemption
}

// Exemption is one exemption by path of a rule that still stands in the
// answer: the paths it is not held on, and why.
type Exemption struct {
	Paths  string `json:"paths"`
	Reason string `json:"reason"`
}

// Column is one extra column of a row: its name as the query gave it, and its
// value. Its name is a key of the row in JSON, so it is not empty, not "id" or
// "text" or "except", and not repeated in a row.
type Column struct {
	Name  string
	Value string
}

// ErrBadColumn is the refusal of an extra column whose name is empty, "id",
// "text" or "except", or repeated in its row, and of a control character.
var ErrBadColumn = errors.New("answer: an extra column needs a name of its own")

// checkColumns is why a row's exemptions or extra columns cannot be printed,
// or nil.
func checkColumns(r Row) error {
	for _, e := range r.Except {
		if control(e.Paths, "") || control(e.Reason, "") {
			return fmt.Errorf("%w: the rule %q has a control character in an exemption", ErrBadColumn, r.ID)
		}
	}
	for i, c := range r.Extra {
		if c.Name == "" || c.Name == "id" || c.Name == "text" || c.Name == "except" || slices.ContainsFunc(r.Extra[:i], func(d Column) bool { return d.Name == c.Name }) {
			return fmt.Errorf("%w: the rule %q has the column %q", ErrBadColumn, r.ID, c.Name)
		}
		// a name is one line; a value may run over lines, which text indents,
		// but no other control character, such as a carriage return
		if control(c.Name, "") || control(c.Value, "\n\t") {
			return fmt.Errorf("%w: the rule %q has a control character in the column %q", ErrBadColumn, r.ID, c.Name)
		}
	}
	return nil
}

// control is whether s holds a control character not in allowed: C0, DEL,
// or C1, whose next line (U+0085) breaks a line and whose CSI (U+009B)
// starts a terminal's escape.
func control(s, allowed string) bool {
	for _, r := range s {
		if (r < 0x20 || (r >= 0x7f && r <= 0x9f)) && !strings.ContainsRune(allowed, r) {
			return true
		}
	}
	return false
}

// Group is one reason: the scope that held, with the rules it gave.
type Group struct {
	ID          string
	Description string
	Level       Level
	Tags        []string // the scope's required tags
	Rows        []Row
}

// Options say how much to show.
type Options struct {
	// Limit is the size guard in tokens; below 1 it is DefaultLimit.
	Limit int
	// Offset is how many rows, in the order the answer lists them, a
	// continuation has already given.
	Offset int
	// Next is the exact command that gives the rows from offset on. A cut
	// answer needs it, and Text and JSON refuse a cut without it.
	Next func(offset int) string
	// reserve is the tokens of what a caller in this package prints after
	// the answer, such as Grouped's closing lines: the guard counts them, and
	// the limit is still printed as given.
	reserve int
	// Printed is all that is printed for the answer's text. Where it is given,
	// the guard counts it, and a cut answer's last line counts the rows left out.
	Printed func(rendered string) string
	// Short, where given, is set when the answer leaves rows out.
	Short *bool
}

// size is what the guard counts for a rendering.
func (o Options) size(rendered string) int {
	if o.Printed != nil {
		rendered = o.Printed(rendered)
	}
	return Estimate(rendered) + o.reserve
}

// Estimate is the tokens of a text: its characters (runes, not bytes) over
// four, rounded up. It is an estimate, the same one for every caller, and no
// tokenizer; gragas knows no model.
func Estimate(s string) int {
	n := 0
	for range s {
		n++
	}
	return (n + 3) / 4
}

// ErrNoNext is the refusal of a cut answer given no command for the next rows.
var ErrNoNext = errors.New("answer: a cut answer needs the command that gives the next rows")

// page is the answer's plan: the groups in the order they are listed, and
// which rows of that order one page shows.
type page struct {
	groups []Group
	total  int
	from   int
	to     int
	limit  int
	size   int  // the estimate of the whole answer, uncut
	cut    bool // a continuation or an answer over the guard: the index and the range are shown
	next   func(int) string
	hook   bool // the last line of a cut page counts the rows left out
}

// ordered is the groups with file-level ones first, each level in the order
// handed in.
func ordered(groups []Group) ([]Group, error) {
	seen := map[string]bool{}
	for _, g := range groups {
		if seen[g.ID] {
			return nil, fmt.Errorf("answer: the group %q is listed twice", g.ID)
		}
		seen[g.ID] = true
		for _, r := range g.Rows {
			if err := checkColumns(r); err != nil {
				return nil, err
			}
		}
	}
	out := slices.Clone(groups)
	slices.SortStableFunc(out, func(a, b Group) int { return int(a.Level) - int(b.Level) })
	return out, nil
}

// plan fits the page to the guard, by the size of the rendering r makes.
func plan(groups []Group, o Options, r func(page) string) (page, error) {
	gs, err := ordered(groups)
	if err != nil {
		return page{}, err
	}
	p := page{groups: gs, limit: o.Limit, next: o.Next, from: o.Offset, hook: o.Printed != nil}
	if p.limit < 1 {
		p.limit = DefaultLimit
	}
	for _, g := range gs {
		p.total += len(g.Rows)
	}
	if p.from < 0 || p.from > p.total {
		return page{}, fmt.Errorf("answer: offset %d is outside the %d rows", p.from, p.total)
	}
	p.to = p.total
	whole := p
	whole.from = 0
	p.size = o.size(r(whole))
	if p.from == 0 && p.size <= p.limit {
		return p, nil
	}
	p.cut = true
	missing := p.next == nil
	if missing {
		p.next = func(int) string { return "" } // only to measure; a page that needs it is refused below
	}
	// the rows that fit: the longest prefix whose page is within the guard,
	// and at least one row, so that a next page always moves on
	p.to = p.from
	for n := p.from + 1; n <= p.total; n++ {
		q := p
		q.to = n
		if n > p.from+1 && o.size(r(q)) > p.limit {
			break
		}
		p.to = n
	}
	if missing && p.to < p.total {
		return page{}, ErrNoNext
	}
	if o.Short != nil {
		*o.Short = p.from > 0 || p.to < p.total
	}
	return p, nil
}

// shown is the rows of group g that the page shows.
func (p page) shown(g Group, start int) []Row {
	lo := max(p.from-start, 0)
	hi := min(p.to-start, len(g.Rows))
	if lo >= hi {
		return nil
	}
	return g.Rows[lo:hi]
}

// reason is why a page stops short.
func (p page) reason() string {
	return fmt.Sprintf("the answer is about %d tokens, over the %d-token limit", p.size, p.limit)
}
