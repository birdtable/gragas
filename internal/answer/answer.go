// Package answer is the size guard of gragas's answers: groups of rows in,
// text or one JSON document out, cut to a token limit without losing the
// reasons. A group is one scope that held (its id, its description, its
// required tags and its rules); a row is one rule. A cut answer lists every
// group with its description and count, then the rows that fit, file-level
// groups first, then says how many it showed of how many, why, and the exact
// command that gives the next rows. It reads no file, runs nothing and
// imports nothing of gragas's: the caller hands the groups in and the
// command's words for "the next rows" in.
package answer

import (
	"errors"
	"fmt"
	"slices"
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

// Row is one rule of a group: its id and the text of its line.
type Row struct {
	ID   string
	Text string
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
}

// Limit is the size guard in tokens: the flag's if it is set, else the
// project's, else the rulebook's, else DefaultLimit. A value below 1 is
// unset.
func Limit(flag, project, rulebook int) int {
	for _, v := range []int{flag, project, rulebook} {
		if v > 0 {
			return v
		}
	}
	return DefaultLimit
}

// Estimate is the tokens of a text: its bytes over four, rounded up. It is an
// estimate, the same one for every caller, and no tokenizer.
func Estimate(s string) int { return (len(s) + 3) / 4 }

// ErrNoNext is the refusal of a cut answer given no command for the next rows.
var ErrNoNext = errors.New("answer: a cut answer needs the command that gives the next rows")

// ErrControl is the refusal of a field that holds a control character. A
// newline in a field would start a line of its own in the text answer and
// could forge the "next:" line, so no field is printed with one.
var ErrControl = errors.New("answer: a field holds a control character")

// control is the refusal of s, the named field's text, if it holds a control
// character (a rune of Unicode category Cc: U+0000 to U+001F and U+007F to
// U+009F, which includes newline, tab and escape), and nil if it holds none.
// The range is written out because the leaf's import list allows no unicode.
func control(field, s string) error {
	for i, r := range s {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return fmt.Errorf("%w: %s has %U at byte %d", ErrControl, field, r, i)
		}
	}
	return nil
}

// printable refuses a control character in any field of the groups, the
// fields the answer prints.
func printable(groups []Group) error {
	for _, g := range groups {
		for _, f := range []struct{ name, s string }{{"group id", g.ID}, {"description of group " + g.ID, g.Description}} {
			if err := control(f.name, f.s); err != nil {
				return err
			}
		}
		for _, t := range g.Tags {
			if err := control("tag of group "+g.ID, t); err != nil {
				return err
			}
		}
		for _, r := range g.Rows {
			if err := control("row id in group "+g.ID, r.ID); err != nil {
				return err
			}
			if err := control("text of row "+r.ID, r.Text); err != nil {
				return err
			}
		}
	}
	return nil
}

// page is the answer's plan: the groups in the order they are listed, and
// which rows of that order one page shows.
type page struct {
	groups []Group
	total  int
	from   int
	to     int
	limit  int
	cut    bool // a continuation or an answer over the guard: the index and the range are shown
	next   func(int) string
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
	}
	out := slices.Clone(groups)
	slices.SortStableFunc(out, func(a, b Group) int { return int(a.Level) - int(b.Level) })
	return out, nil
}

// plan fits the page to the guard, by the size of the rendering r makes.
func plan(groups []Group, o Options, r func(page) string) (page, error) {
	if err := printable(groups); err != nil {
		return page{}, err
	}
	gs, err := ordered(groups)
	if err != nil {
		return page{}, err
	}
	p := page{groups: gs, limit: o.Limit, next: o.Next, from: o.Offset}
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
	if p.from == 0 && Estimate(r(p)) <= p.limit {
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
		if n > p.from+1 && Estimate(r(q)) > p.limit {
			break
		}
		p.to = n
	}
	if missing && p.to < p.total {
		return page{}, ErrNoNext
	}
	if p.to < p.total {
		if err := control("the next command", p.next(p.to)); err != nil {
			return page{}, err
		}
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
	return fmt.Sprintf("the answer is over the %d-token limit", p.limit)
}
