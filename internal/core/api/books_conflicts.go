package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// booksAgree is book holding what holds where rules of two of a pin's
// rulebooks set a setting to two values (settle), among the active rules the
// project at l follows and skips no whole of. settled are those settings and
// stale the lines of change whose values the rulebooks no longer give. It
// refuses a setting nothing decides, and one the rulebooks state differently
// in more than its value. A rulebook's own conflicts are its to mend.
func booksAgree(ctx context.Context, p port.Ports, l project.Loaded, day string, book model.Book) (model.Book, []bookSettled, []staleLine, error) {
	refused := func(err error) (model.Book, []bookSettled, []staleLine, error) { return model.Book{}, nil, nil, err }
	book, err := project.Paired(l.PinPath, book, pairsNotReplaced(l.Pin.Same, book.Replaced))
	if err != nil {
		return refused(projectNotReady(err))
	}
	if !slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return len(r.Books) > 0 }) {
		return book, nil, nil, nil
	}
	over, err := overLines(l.PinPath, l.Pin, book, day)
	if err != nil {
		return refused(projectNotReady(err))
	}
	met := book
	met.Rules = metRules(l, day, book)
	shared := keysOfTwoBooks(met)
	if len(shared.Rules) == 0 && len(over) == 0 {
		return book, nil, nil, nil
	}
	books := make(map[model.RuleID][]string, len(shared.Rules))
	for _, r := range shared.Rules {
		books[r.ID] = r.Books
	}
	rk := newRankers(p.Plugins, l.Root).reading(book.Identity)
	rank := rk.of(ctx)
	conflicts := link.Conflicts(rk.told(ctx, shared), rank)
	current, stale := linesAnswering(over, conflicts, books, met.Rules, rank)
	done, open := decided(conflicts, books, current, l.Pin.Prefer, rank)
	// a tool no plugin serves ranks no pair: values that are equal still make no
	// conflict, and values that differ are refused, with what was not ranked
	closed := rk.close()
	if _, unserved := errors.AsType[*UnservedTools](closed); closed != nil && !unserved {
		return refused(closed)
	}
	if err := undecided(open, books, closed); err != nil {
		return refused(err)
	}
	return bookWith(book, met.Rules, done), done, stale, nil
}

// pairsNotReplaced are those of pairs whose new rule is none of replaced, the
// rules the project's own rules took out of the book, by any of their ids.
func pairsNotReplaced(pairs []model.PinPair, replaced []model.Rule) []model.PinPair {
	return slices.DeleteFunc(slices.Clone(pairs), func(p model.PinPair) bool {
		return slices.ContainsFunc(replaced, func(r model.Rule) bool {
			return string(r.ID) == p.New || slices.Contains(r.Aliases, model.RuleID(p.New))
		})
	})
}

// setTwoWays is whether two rulebooks of book set a setting two ways, among all
// its rules: no line of a pin is read.
func setTwoWays(ctx context.Context, p port.Ports, root model.Root, book model.Book) (bool, error) {
	shared := keysOfTwoBooks(book)
	if len(shared.Rules) == 0 {
		return false, nil
	}
	books := make(map[model.RuleID][]string, len(shared.Rules))
	for _, r := range shared.Rules {
		books[r.ID] = r.Books
	}
	rk := newRankers(p.Plugins, root).reading(book.Identity)
	rank := rk.of(ctx)
	two := slices.ContainsFunc(link.Conflicts(rk.told(ctx, shared), rank), func(c model.Conflict) bool {
		return len(sidesOf(c, books)) > 1
	})
	closed := rk.close()
	if _, unserved := errors.AsType[*UnservedTools](closed); closed != nil && !unserved {
		return false, closed
	}
	return two, nil
}

// overLines are the pin's lines of change that answer two rulebooks.
func overLines(pinPath string, pin model.Pin, book model.Book, day string) ([]project.Changed, error) {
	changes, err := changesOf(pinPath, pin, book, day)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(changes, func(c project.Changed) bool { return len(c.Line.Over) == 0 }), nil
}

// sidesOf is the value each rulebook gives in c, none where no two sides are
// of rulebooks apart.
func sidesOf(c model.Conflict, books map[model.RuleID][]string) []bookValue {
	var out []bookValue
	apart := false
	for i, a := range c.Sides {
		for _, b := range c.Sides[i+1:] {
			apart = apart || apartBooks(books[a.Rule], books[b.Rule])
		}
		for _, name := range books[a.Rule] {
			if !slices.ContainsFunc(out, func(v bookValue) bool { return v.book == name }) {
				out = append(out, bookValue{book: name, rule: a.Rule, value: a.Value})
			}
		}
	}
	if !apart {
		return nil
	}
	return out
}

// lineToAnswer is the line of change that answers the sides of the setting of
// tool and key, with the value of the first of them to be written over. The
// line is told in words, as a "key" written as the pin writes it reads as a
// secret and hides the whole message.
func lineToAnswer(tool, key string, rule model.RuleID, sides []bookValue) string {
	over := make([]string, len(sides))
	for i, s := range sides {
		over[i] = fmt.Sprintf(`{"book": %s, "value": %s}`, valueShown(s.book), valueShown(s.value))
	}
	return fmt.Sprintf(`with rule %s, tool %s, key %s, value %s, over [%s] and a reason`,
		rule, tool, key, valueShown(sides[0].value), strings.Join(over, ", "))
}

// valueShown is v as the pin writes it.
func valueShown(v any) string {
	text, err := valueSaid(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return text
}

// metRules are the rules of book two rulebooks of the project at l can set
// apart: the active ones it follows and skips no whole of.
func metRules(l project.Loaded, day string, book model.Book) []model.Rule {
	left := map[model.RuleID]bool{}
	for _, r := range pinLeftOut(book, l.Folder, project.TakeOf(l.Pin, book.Rules), l.Pin.Skips, day) {
		if len(r.Folders) == 0 {
			left[model.RuleID(r.Rule)] = true
		}
	}
	followed := followedBy([]unit{{scope: project.DeclaredScope(book, l.Pin.Tags)}})
	return slices.DeleteFunc(slices.Clone(book.Rules), func(r model.Rule) bool {
		return r.Own || r.Status != model.Active || left[r.ID] || !followed(r)
	})
}

// linesAnswering parts over, the lines of change that name two rulebooks, into those
// whose values rules still give, by setting, and those they no longer do. Where
// the setting is a conflict of two rulebooks its sides are what they give, so a
// value another rule of the rulebook tightens is none.
func linesAnswering(over []project.Changed, conflicts []model.Conflict, books map[model.RuleID][]string, rules []model.Rule, rank func(string) link.Rank) (map[[2]string]*project.Changed, []staleLine) {
	var stale []staleLine
	current := map[[2]string]*project.Changed{}
	for _, c := range over {
		values := bookValuesAt(rules, c.Tool, c.Key)
		if i := slices.IndexFunc(conflicts, func(k model.Conflict) bool {
			return k.Entry.Tool == c.Tool && k.Entry.Key == c.Key && len(sidesOf(k, books)) > 1
		}); i >= 0 {
			values = sidesOf(conflicts[i], books)
		}
		if moved := lineMoved(c.Line, values, rank(c.Tool), c.Key); len(moved) > 0 {
			stale = append(stale, staleLine{line: c.Line.Line, at: c.At, rule: c.Rule, tool: c.Tool, key: c.Key, moved: moved})
			continue
		}
		current[[2]string{c.Tool, c.Key}] = &c
	}
	return current, stale
}

// decided is each setting of conflicts that two rulebooks set to two values,
// with what holds of it, and the conflicts nothing decides.
func decided(conflicts []model.Conflict, books map[model.RuleID][]string, current map[[2]string]*project.Changed, prefer []string, rank func(string) link.Rank) ([]bookSettled, []model.Conflict) {
	var done []bookSettled
	var open []model.Conflict
	for _, c := range conflicts {
		s := bookSettled{tool: c.Entry.Tool, key: c.Entry.Key, sides: sidesOf(c, books)}
		if len(s.sides) < 2 {
			continue
		}
		if !slices.Equal(c.Differs, []string{"value"}) {
			open = append(open, c)
			continue
		}
		s = settle(s, current[[2]string{s.tool, s.key}], prefer, rank(s.tool))
		if s.by == byNothing {
			open = append(open, c)
		}
		done = append(done, s)
	}
	return done, open
}

// undecided is the refusal of the first of open, the conflicts nothing decides,
// nil for none. closed is what the ranking ended on.
func undecided(open []model.Conflict, books map[model.RuleID][]string, closed error) error {
	for _, c := range open {
		for i, a := range c.Sides {
			for _, b := range c.Sides[i+1:] {
				if !apartBooks(books[a.Rule], books[b.Rule]) {
					continue
				}
				way := "skip one of the two rules in the pin"
				if slices.Equal(c.Differs, []string{"value"}) {
					way = "which value is looser can't be said, so choose one with a line of change in the pin, " +
						lineToAnswer(c.Entry.Tool, c.Entry.Key, a.Rule, sidesOf(c, books)) + ", or " + way
				}
				err := fmt.Errorf("%w: %s %s: %s is set two ways, by %s and by %s: %s",
					ErrNotReady, c.Entry.Tool, c.Entry.Target, c.Entry.Key,
					sideSaid(a, books[a.Rule], c.Differs), sideSaid(b, books[b.Rule], c.Differs), way)
				if closed != nil {
					return fmt.Errorf("%w; %w", err, closed)
				}
				return err
			}
		}
	}
	return nil
}

// apartBooks is whether no rulebook holds both a rule of the books a and one
// of the books b.
func apartBooks(a, b []string) bool {
	return !slices.ContainsFunc(a, func(name string) bool { return slices.Contains(b, name) })
}

// sideSaid is the side s of a conflict: its rule, the rulebooks that have it,
// and what it states of each thing the two sides differ in.
func sideSaid(s model.ConflictSide, books, differs []string) string {
	said := []string{}
	for _, what := range differs {
		var v any
		switch what {
		case "value":
			v = s.Value
		case "options":
			v = s.Options
		case "severity":
			v = s.Severity
		default:
			continue
		}
		said = append(said, what+" "+valueShown(v))
	}
	return fmt.Sprintf("rule %s of %s (%s)", s.Rule, strings.Join(books, " and "), strings.Join(said, ", "))
}

// keysOfTwoBooks is b with only the bindings on a key of a tool that rules of
// two rulebooks hold, and only the rules that keep one.
func keysOfTwoBooks(b model.Book) model.Book {
	held := map[[2]string][]model.Rule{}
	for _, r := range b.Rules {
		for _, x := range r.Bindings {
			held[[2]string{x.Tool, x.Key}] = append(held[[2]string{x.Tool, x.Key}], r)
		}
	}
	out := b
	out.Rules = nil
	for _, r := range b.Rules {
		r.Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), func(x model.Binding) bool {
			return !slices.ContainsFunc(held[[2]string{x.Tool, x.Key}], func(other model.Rule) bool { return apartBooks(r.Books, other.Books) })
		})
		if len(r.Bindings) > 0 {
			out.Rules = append(out.Rules, r)
		}
	}
	return out
}
