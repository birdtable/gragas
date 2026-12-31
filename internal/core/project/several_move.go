package project

// The move of one rulebook of a pin that lists several (spec S39, S40). A rule
// is known here by the rulebook that has it and its id there, which the join
// writes another way (link.Join), so that what a line of the pin names before
// the move and after it can be compared.

import (
	"cmp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// BookRule is a rule as one rulebook of a pin has it: the name the pin gives
// the rulebook and the rule's id there.
type BookRule struct{ Book, ID string }

func (r BookRule) String() string { return r.ID + " of " + r.Book }

// Follow is what a move makes of a rule: the rulebook and the id it has after
// it, and false where the move leaves no such rule.
type Follow func(BookRule) (BookRule, bool)

// bareID is a written id without the rulebook before it.
func bareID(id model.RuleID) string {
	_, local, _ := id.Booked()
	return string(local)
}

// inBooks are the rules r of a join stands for, one for each rulebook that has
// it.
func inBooks(r model.Rule) []BookRule {
	out := make([]BookRule, 0, len(r.Books))
	for _, b := range r.Books {
		out = append(out, BookRule{b, bareID(r.ID)})
	}
	return out
}

// FollowUpgrade follows a rule through the upgrade of the rulebook moved, to
// the joined rules now: one of another rulebook stays as it is, and one of
// moved is the rule that has its id there, or has it as an alias, where that
// is the same rule as in old.
func FollowUpgrade(moved string, old, now []model.Rule, same SameRule) Follow {
	return func(at BookRule) (BookRule, bool) {
		if at.Book != moved {
			return at, true
		}
		has := func(alias model.RuleID) bool { return bareID(alias) == at.ID }
		i := slices.IndexFunc(now, func(r model.Rule) bool {
			return slices.Contains(r.Books, moved) && bareID(r.ID) == at.ID
		})
		if i < 0 {
			i = slices.IndexFunc(now, func(r model.Rule) bool {
				return slices.Contains(r.Books, moved) && slices.ContainsFunc(r.Aliases, has)
			})
		}
		if i < 0 {
			return BookRule{}, false
		}
		j := slices.IndexFunc(old, func(r model.Rule) bool {
			return slices.Contains(r.Books, moved) && bareID(r.ID) == at.ID
		})
		if j >= 0 && !same(old[j], now[i]) {
			return BookRule{}, false
		}
		return BookRule{moved, bareID(now[i].ID)}, true
	}
}

// FollowSame is follow, and where that finds no rule after the move, the rule
// of now in the same rulebook that is the same rule as the one in old. So is a
// rule found that has its old id back, as where a base goes back: the id it had
// before the move stands among no rule's old ids.
func FollowSame(follow Follow, old, now []model.Rule, same SameRule) Follow {
	return func(at BookRule) (BookRule, bool) {
		if to, ok := follow(at); ok {
			return to, true
		}
		here := func(r model.Rule) bool { return slices.Contains(r.Books, at.Book) }
		i := slices.IndexFunc(old, func(r model.Rule) bool { return here(r) && bareID(r.ID) == at.ID })
		if i < 0 {
			return BookRule{}, false
		}
		j := slices.IndexFunc(now, func(r model.Rule) bool { return here(r) && same(old[i], r) })
		if j < 0 {
			return BookRule{}, false
		}
		return BookRule{at.Book, bareID(now[j].ID)}, true
	}
}

// NamingLine is a line of a pin that names a rule by its id.
type NamingLine struct {
	File string
	Line int
	// What the line is: skip, level or change.
	What string
	// Name is the id or alias the line names, and After the one it names once
	// the move is made, "" for Name.
	Name, After string
	// Book is the rulebook a line of take writes before the id, "" for none.
	Book string
}

// NamingLines are the lines of skip, level and change that name a rule by id,
// of the project's pin at file and of each package's.
func NamingLines(file string, pin model.Pin, packages []PackagePin) []NamingLine {
	var out []NamingLine
	of := func(file string, pin model.Pin) {
		for _, s := range pin.Skips {
			if s.Rule != "" {
				out = append(out, NamingLine{File: file, Line: s.Line, What: "skip", Name: s.Rule})
			}
		}
		for _, k := range pin.Levels {
			if name, ok := strings.CutPrefix(k.For, "rule:"); ok {
				out = append(out, NamingLine{File: file, Line: k.Line, What: "level", Name: name})
			}
		}
		for _, k := range pin.Changes {
			out = append(out, NamingLine{File: file, Line: k.Line, What: "change", Name: k.Rule})
		}
	}
	of(file, pin)
	for _, p := range packages {
		of(p.Path, p.Pin)
	}
	return out
}

// Rebound is the first line of lines that would name other rules after the move
// follow makes of old into now, with the rules it names before and after, and
// false where every line names the same ones. A rule the move leaves out is
// named by no line after it; one the move adds under an id that a line names is
// one more rule that the line would cover, so the line is rebound. A line also
// stands where the rules it named are, one for one and each in its rulebook,
// the rules it names after, as FollowSame finds them with same.
func Rebound(old, now []model.Rule, follow Follow, same SameRule, lines []NamingLine) (NamingLine, []BookRule, []BookRule, bool) {
	back := FollowSame(follow, old, now, same)
	for _, line := range lines {
		was := namedWas(old, line.Name)
		named := namedIn(now, cmp.Or(line.After, line.Name))
		if all := followed(was, back); len(all) == len(was) && sameRules(all, named) {
			continue
		}
		if !sameRules(followed(was, follow), named) {
			return line, was, named, true
		}
	}
	return NamingLine{}, nil, nil, false
}

// Untaken is the first line of take that takes a rule of the rulebook moved
// in old, and not the rule that one is after the move follow makes into now,
// with the rule it takes before and, where the line would take that rule today
// by the id it has after the move too, that id. False where no line lets a rule
// go so. A line of a rule that the move leaves out takes nothing after it,
// which is not this. Each line's Name is the id the rulebook moved writes.
func Untaken(old, now []model.Rule, follow Follow, moved string, lines []NamingLine) (NamingLine, BookRule, string, bool) {
	for _, line := range lines {
		k := model.Take{Rule: line.Name}
		for _, r := range old {
			if !slices.Contains(r.Books, moved) || !takesOwn(r, k) {
				continue
			}
			at := BookRule{moved, bareID(r.ID)}
			to, ok := follow(at)
			taken := func(n model.Rule) bool {
				return slices.Contains(n.Books, moved) && bareID(n.ID) == to.ID && takesOwn(n, k)
			}
			if !ok || slices.ContainsFunc(now, taken) {
				continue
			}
			if !takesOwn(r, model.Take{Rule: to.ID}) {
				return line, at, "", true
			}
			return line, at, to.ID, true
		}
	}
	return NamingLine{}, BookRule{}, "", false
}

// TakeLines are the lines of take that name a rule of the rulebook moved by id:
// those of take, of the project's pin at file, and those of each package's,
// which name a rule of another rulebook than the first as <book>:<id>.
func TakeLines(file string, take []model.Take, packages []PackagePin, moved string, first bool) []NamingLine {
	var out []NamingLine
	for _, k := range take {
		if k.Rule != "" {
			out = append(out, NamingLine{File: file, Line: k.Line, What: "take", Name: k.Rule})
		}
	}
	for _, p := range packages {
		for _, k := range p.Pin.Take {
			book, local, booked := model.RuleID(k.Rule).Booked()
			switch {
			case booked && book == moved:
				out = append(out, NamingLine{File: p.Path, Line: k.Line, What: "take", Name: string(local), Book: book + ":"})
			case !booked && first && k.Rule != "":
				out = append(out, NamingLine{File: p.Path, Line: k.Line, What: "take", Name: k.Rule})
			}
		}
	}
	return out
}

// followed are the rules of was that follow finds after the move.
func followed(was []BookRule, follow Follow) (out []BookRule) {
	for _, at := range was {
		if to, ok := follow(at); ok {
			out = append(out, to)
		}
	}
	return out
}

// RulesNamed are the rules of each rulebook that name means among rules.
func RulesNamed(rules []model.Rule, name string) []BookRule { return namedIn(rules, name) }

// namedIn are the rules of each rulebook that name means among rules.
func namedIn(rules []model.Rule, name string) []BookRule {
	r, ok := ruleNamed(rules, name)
	if !ok {
		return nil
	}
	return inBooks(r)
}

// namedWas is namedIn of the rules before a move, where <book>:<id> of a rule
// that rulebook shares is that rulebook's rule, which a move may make stand
// alone.
func namedWas(rules []model.Rule, name string) []BookRule {
	if was := namedIn(rules, name); len(was) > 0 {
		return was
	}
	book, local, later := model.RuleID(name).Booked()
	has := func(r model.Rule) bool { return slices.Contains(r.Books, book) && bareID(r.ID) == string(local) }
	if !later || !slices.ContainsFunc(rules, has) {
		return nil
	}
	return []BookRule{{book, string(local)}}
}

func sameRules(a, b []BookRule) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(r BookRule) bool { return !slices.Contains(b, r) })
}

// IDsAfter is, for each rule of old, every id that its rulebooks' rules have
// among now: one for each where a shared rule splits, and the one the rulebook
// that stays writes where another drops it. A rule that a rulebook has no more
// keeps its old id too, where no rule of now takes it, so that what was in force
// there is still known.
func IDsAfter(old, now []model.Rule, same SameRule) map[model.RuleID][]model.RuleID {
	held := map[BookRule]model.RuleID{}
	for _, r := range now {
		for _, at := range inBooks(r) {
			held[at] = r.ID
		}
	}
	follow := func(at BookRule) (BookRule, bool) {
		if !slices.ContainsFunc(now, func(r model.Rule) bool { return slices.Contains(r.Books, at.Book) }) {
			return BookRule{}, false
		}
		return FollowSame(FollowUpgrade(at.Book, old, now, same), old, now, same)(at)
	}
	out := map[model.RuleID][]model.RuleID{}
	taken := map[model.RuleID]bool{}
	for _, r := range old {
		ids, _ := becomes(r, follow, held)
		out[r.ID] = ids
		for _, id := range ids {
			taken[id] = true
		}
	}
	for _, r := range old {
		if _, gone := followedBooks(r, follow); len(gone) > 0 && !taken[r.ID] {
			out[r.ID] = append(out[r.ID], r.ID)
		}
	}
	return out
}

// Sharing is what a plan says of the rules that two rulebooks shared and no
// longer do, and of those they share now: one that splits or that a rulebook
// drops, two that become one, and one that a rulebook adds a rule alike to.
func Sharing(old, now []model.Rule, follow Follow) []string {
	// the rule of now that holds each rule of a rulebook
	held := map[BookRule]model.RuleID{}
	for _, r := range now {
		for _, at := range inBooks(r) {
			held[at] = r.ID
		}
	}
	var out []string
	from := map[model.RuleID][]model.RuleID{}
	// the rulebooks whose rule of before a rule of now holds
	had := map[model.RuleID][]string{}
	for _, r := range old {
		became, each := becomes(r, follow, held)
		stay, gone := followedBooks(r, follow)
		for _, at := range stay {
			had[held[at]] = append(had[held[at]], at.Book)
		}
		for _, id := range became {
			from[id] = append(from[id], r.ID)
		}
		switch {
		case len(became) > 1:
			out = append(out, "rule "+string(r.ID)+" is shared no longer: it stands as "+strings.Join(each, " and as "))
		case len(became) == 1 && len(gone) > 0:
			out = append(out, "rule "+string(r.ID)+" is shared no longer: "+strings.Join(gone, " and ")+" has it no more, and it stands for "+strings.Join(booksOf(stay), " and ")+" alone")
		}
	}
	for _, r := range now {
		was := from[r.ID]
		added := slices.DeleteFunc(slices.Clone(r.Books), func(b string) bool { return slices.Contains(had[r.ID], b) })
		switch {
		case len(was) > 1:
			names := make([]string, len(was))
			for i, id := range was {
				names[i] = string(id)
			}
			out = append(out, "rules "+strings.Join(names, " and ")+" are shared now: one rule, "+string(r.ID))
		case len(was) == 1 && len(added) > 0:
			out = append(out, "rule "+string(r.ID)+" is shared now: "+strings.Join(added, " and ")+" has it too")
		}
	}
	return out
}

// Reassigned is what a plan says, above its yes, of each id without a rulebook
// that means another rule after the move of the rulebook moved. A skip comment
// in the code may name such an id, and gragas neither searches the code nor
// rewrites it (S40).
func Reassigned(old, now []model.Rule, follow Follow, moved string) []string {
	var out []string
	for _, r := range old {
		for _, id := range slices.Concat([]model.RuleID{r.ID}, r.Aliases) {
			if _, _, booked := id.Booked(); booked {
				continue
			}
			was, means := namedIn(old, string(id)), namedIn(now, string(id))
			if !reassigned(was, means, follow) {
				continue
			}
			out = append(out, string(id)+" meant "+SaidRules(was)+", and after the move of "+moved+" it means "+SaidRules(means)+
				": a skip comment in the code with that id now counts for what it means then")
		}
	}
	return out
}

// reassigned is true where a name that meant the rules was, and now means the
// rules means, has let one of them go to another name, or means none of them.
func reassigned(was, means []BookRule, follow Follow) bool {
	if len(was) == 0 || len(means) == 0 {
		return false
	}
	var meant []BookRule
	for _, at := range was {
		if to, ok := follow(at); ok {
			meant = append(meant, to)
		}
	}
	among := func(of []BookRule) func(BookRule) bool {
		return func(r BookRule) bool { return slices.Contains(of, r) }
	}
	lost := slices.ContainsFunc(meant, func(r BookRule) bool { return !among(means)(r) })
	return lost || !slices.ContainsFunc(means, among(meant))
}

// SaidRules are rules as a sentence names them.
func SaidRules(of []BookRule) string {
	each := make([]string, len(of))
	for i, at := range of {
		each[i] = at.String()
	}
	return strings.Join(each, " and ")
}

// followedBooks are where each rulebook's rule of r is after the move, and the
// rulebooks that have it no more.
func followedBooks(r model.Rule, follow Follow) (stay []BookRule, gone []string) {
	for _, at := range inBooks(r) {
		if to, ok := follow(at); ok {
			stay = append(stay, to)
		} else {
			gone = append(gone, at.Book)
		}
	}
	return stay, gone
}

// booksOf are the rulebooks of rules.
func booksOf(rules []BookRule) []string {
	out := make([]string, len(rules))
	for i, r := range rules {
		out[i] = r.Book
	}
	return out
}

// becomes are the rules that the rule r turns into, held naming the one that
// has each rule of a rulebook, and each of them said with its rulebook.
func becomes(r model.Rule, follow Follow, held map[BookRule]model.RuleID) (ids []model.RuleID, each []string) {
	for _, at := range inBooks(r) {
		to, ok := follow(at)
		if !ok {
			continue
		}
		id, ok := held[to]
		if !ok {
			continue
		}
		each = append(each, string(id)+" for "+at.Book)
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, each
}

// SwitchOfSeveral is in, a switch of the rulebook in.From to in.To in a pin of
// several, whose releases joined hold the rules from and to: a record of the
// project's that names a rule only the rulebook left has moves as a rule map
// says, to the id the join writes, and one of a rule that a rulebook which
// stays has goes with that rulebook's rule.
func SwitchOfSeveral(in SwitchInput, from, to []model.Rule) SwitchInput {
	left, arrived := in.From.Rulebook, in.To.Rulebook
	in.Left = func(name string) (string, bool) {
		r, ok := ruleNamed(from, name)
		if !ok || len(r.Books) != 1 || r.Books[0] != left {
			return "", false
		}
		return bareID(r.ID), true
	}
	in.As = func(id model.RuleID) model.RuleID {
		for _, r := range to {
			if slices.Contains(r.Books, arrived) && bareID(r.ID) == string(id) {
				return r.ID
			}
		}
		return id
	}
	in.Stays = staying(from, to, left)
	in.Joined, in.Names = to, map[model.RuleID]string{}
	for _, r := range from {
		if len(r.Books) == 1 && r.Books[0] == left {
			in.Names[model.RuleID(bareID(r.ID))] = string(r.ID)
		}
	}
	return in
}

// staying is, for a name among the rules old of a join, the id that the join
// now, made by a switch of the rulebook left, writes for that rule of a
// rulebook which stays, and false where left alone had it.
func staying(old, now []model.Rule, left string) func(string) (model.RuleID, bool) {
	return func(name string) (model.RuleID, bool) {
		r, ok := ruleNamed(old, name)
		if !ok {
			return "", false
		}
		for _, at := range inBooks(r) {
			if at.Book == left {
				continue
			}
			for _, n := range now {
				if slices.Contains(n.Books, at.Book) && bareID(n.ID) == at.ID {
					return n.ID, true
				}
			}
		}
		return "", false
	}
}

// KeptWaits are the rows that wait after a switch of the rulebook left of a pin
// of several, whose releases joined hold the rules old before it and now after
// it: those of a rule a rulebook that stays has, each under the id it has then.
// A switch takes what arrives whole, so a row goes where the rulebook came
// has the rule too, and nothing of the others' (S28, S39).
func KeptWaits(waits []model.LockWait, old, now []model.Rule, left, came string) []model.LockWait {
	stays := staying(old, now, left)
	var out []model.LockWait
	for _, w := range waits {
		id, ok := stays(string(w.Rule))
		if ok && !slices.ContainsFunc(now, func(r model.Rule) bool { return r.ID == id && slices.Contains(r.Books, came) }) {
			w.Rule = id
			out = append(out, w)
		}
	}
	return out
}

// FollowSwitch follows a rule through the switch in: one of another rulebook
// stays as it is, and one of the rulebook left is the rule a rule map says it
// is, none where no map says one.
func FollowSwitch(in SwitchInput) Follow {
	rows, _, _ := switchRows(in)
	return func(at BookRule) (BookRule, bool) {
		if at.Book != in.From.Rulebook {
			return at, true
		}
		to, _ := switchTo(in, rows, at.ID)
		if to == "" {
			return BookRule{}, false
		}
		return BookRule{in.To.Rulebook, string(to)}, true
	}
}
