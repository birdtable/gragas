package coreapi

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// mostMoved is how many entry names a line of a moved list holds before the
// rest are counted.
const mostMoved = 20

// presetListKind is the history line of a list whose entries changed.
const presetListKind = "preset-list"

// listMove is what differs between the list a rulebook holds and the one read
// from the tool now.
type listMove struct {
	tool, file string
	from, to   string
	came, gone []string
	// before and after are how many entries of each list no rule covers.
	before, after int
	// bound are the entries gone that a rule is bound to.
	bound []boundGone
}

// boundGone is an entry that is gone and the rules bound to it.
type boundGone struct {
	entry string
	rules []model.RuleID
}

// moveOf compares the list held with the one read now. held is the standing of
// each rule of book.
func moveOf(book model.Book, held []model.Held, file string, old, now model.Upstream) listMove {
	m := listMove{tool: now.Tool, file: file, from: old.ToolVersion, to: now.ToolVersion,
		came: entriesNotIn(now.Observed, old.Observed), gone: entriesNotIn(old.Observed, now.Observed),
		before: len(link.Coverage(book, held, map[string]model.Upstream{old.Tool: old}).Unmapped),
		after:  len(link.Coverage(book, held, map[string]model.Upstream{now.Tool: now}).Unmapped)}
	bound := link.BoundKeys(book, held, now.Tool)
	for _, e := range m.gone {
		if rules := bound[e]; len(rules) > 0 {
			m.bound = append(m.bound, boundGone{entry: e, rules: rules})
		}
	}
	return m
}

// entriesNotIn is each of a that b does not hold, sorted.
func entriesNotIn(a, b []string) []string {
	var out []string
	for _, e := range a {
		if !slices.Contains(b, e) {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, canon.Compare)
	return out
}

// entry is the history line of the move, and whether one is owed: none for a
// list that is kept, or whose entries are the ones it had. It holds digests
// alone, for a line of the chain can never be taken out again and the names are
// a plugin's words.
func (m listMove) entry(old, now model.Upstream) (format.Entry, bool, error) {
	if len(m.bound) > 0 || len(m.came)+len(m.gone) == 0 {
		return format.Entry{}, false, nil
	}
	was, err := entriesDigest(old.Observed)
	if err != nil {
		return format.Entry{}, false, err
	}
	is, err := entriesDigest(now.Observed)
	if err != nil {
		return format.Entry{}, false, err
	}
	version := model.FieldChange{Field: "tool-version", After: model.Digest(digest.Prefixed([]byte(m.to)))}
	if m.from != "" {
		version.Before = model.Digest(digest.Prefixed([]byte(m.from)))
	}
	return format.Entry{Kind: presetListKind, Entity: "tool:" + m.tool,
		Changed: []model.FieldChange{{Field: "entries", Before: was, After: is}, version}}, true, nil
}

// entriesDigest is the digest of a list's entries, whatever order they are in.
func entriesDigest(entries []string) (model.Digest, error) {
	d, err := canon.DigestOf(textValues(slices.SortedFunc(slices.Values(entries), canon.Compare)))
	if err != nil {
		return "", fmt.Errorf("digest a list's entries: %w", err)
	}
	return model.Digest(d.String()), nil
}

func textValues(list []string) canon.Array {
	out := canon.Array{}
	for _, e := range list {
		out = append(out, canon.String(e))
	}
	return out
}

// notes are the lines of the move. An entry and a version are a plugin's words,
// so each is said whole before the list is cut.
func (m listMove) notes() []project.Said {
	out := []project.Said{m.note(func(say func(string) string) string {
		from := "a version the list does not name"
		if m.from != "" {
			from = plugin.Shown(say(m.from))
		}
		return fmt.Sprintf("read from %s %s, now %s; %s; %s; no rule covers %d before and %d after",
			say(m.tool), from, plugin.Shown(say(m.to)), movedSaid("added", m.came, say), movedSaid("gone", m.gone, say), m.before, m.after)
	})}
	for _, b := range m.bound {
		out = append(out, m.note(func(say func(string) string) string {
			rules := make([]string, len(b.rules))
			for i, r := range b.rules {
				rules[i] = say(string(r))
			}
			return fmt.Sprintf("kept as it is: %s is gone and bound by %s; change the binding, then run gragas preset --apply",
				plugin.Shown(say(b.entry)), strings.Join(rules, ", "))
		}))
	}
	return out
}

func (m listMove) note(what project.Said) project.Said {
	return func(say func(string) string) string { return saidBy("/", m.file, say) + ": " + what(say) }
}

// movedSaid is how many entries names holds, as what, and their names, the
// first mostMoved of them.
func movedSaid(what string, names []string, say func(string) string) string {
	out := model.Plural(len(names), "entry") + " " + what
	if len(names) == 0 {
		return out
	}
	shown := make([]string, min(len(names), mostMoved))
	for i := range shown {
		shown[i] = plugin.Shown(say(names[i]))
	}
	out += ": " + strings.Join(shown, ", ")
	if more := len(names) - len(shown); more > 0 {
		out += fmt.Sprintf(" and %d more", more)
	}
	return out
}

// standingOf is the standing of each rule of book, as its bindings make it.
func standingOf(ctx context.Context, p port.Ports, book model.Book) ([]model.Held, error) {
	held, err := ViewStanding(ctx, p, nil, book, model.Grid{}, model.Chain{})
	if err != nil {
		return nil, fmt.Errorf("derive what is held: %w", err)
	}
	return held, nil
}
