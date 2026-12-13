package lifecycle

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// A hint names a command the tree has built. No command changes a rulebook's
// files by hand now that the authoring commands are gone, so a change names
// none and the guard says no command changes it, until the commands that come
// back (rule new, edit and retire) give theirs. A test of the root walks
// GuardCommands, which is built from the same functions the guard prints
// from, and fails on a hint that names a command the root lacks.

// The commands of the two files no field belongs to.
const (
	bindingsCommand   = ""
	exclusionsCommand = ""
)

// ruleField is one lifecycle field of a rule (S59): its name as the file
// spells it, its value, and the command that changes it.
type ruleField struct {
	name    string
	of      func(model.Rule) any
	command func(id string, before, after model.Rule) string
}

// ruleFields are a rule's lifecycle fields, S59's list: id and aliases,
// status, strength, scope and its exemptions, owner, review-by, zero-by,
// relations, origin, replaced-by, the sources list and the bindings. The
// statement, the reasoning and the pairs are prose, and free.
func ruleFields() []ruleField {
	none := func(string, model.Rule, model.Rule) string { return "" }
	return []ruleField{
		{"aliases", func(r model.Rule) any { return r.Aliases }, none},
		{"status", func(r model.Rule) any { return r.Status }, none},
		{"strength", func(r model.Rule) any { return r.Strength }, none},
		{"scope", func(r model.Rule) any { return r.Scope }, none},
		{"exemptions", func(r model.Rule) any { return r.Exemptions }, none},
		{"owner", func(r model.Rule) any { return r.Owner }, none},
		{"review_by", func(r model.Rule) any { return r.ReviewBy }, none},
		{"zero_by", func(r model.Rule) any { return r.ZeroBy }, none},
		{"relations", func(r model.Rule) any { return r.Relations }, none},
		{"origin", func(r model.Rule) any { return r.Origin }, none},
		{"replaced_by", func(r model.Rule) any { return r.ReplacedBy }, none},
		{"sources", func(r model.Rule) any { return r.Sources }, none},
		{"bindings", func(r model.Rule) any { return r.Bindings }, none},
	}
}

// newCommand is the hint for a rule that was not there.
const newCommand = ""

// probe is the id GuardCommands gives each hint, one no rule holds.
const probe = "<id>"

// GuardCommands is every hint the guard can give, as it gives it: each field's
// command for a rule with a probe id, the command of each way a binding
// changes, of each whole file and of each entry list. A test of the root
// checks each against the commands the root registers.
func GuardCommands() []string {
	var out []string
	add := func(cs ...string) {
		for _, c := range cs {
			if c != "" {
				out = append(out, c)
			}
		}
	}
	live := model.Rule{Status: model.Active}
	for _, f := range ruleFields() {
		add(f.command(probe, live, live))
	}
	for _, ba := range [][2]string{{"", "x"}, {"x", ""}, {"x", "y"}} {
		add(BindingCommand(probe, bindingField(model.Binding{}), ba[0], ba[1]))
	}
	add(bindingsCommand, exclusionsCommand, newCommand, retiredRuleCommand(probe))
	add(entriesCommands(sourceEntries(), model.Source{}, model.Source{})...)
	add(entriesCommands(decisionEntries(), model.Decision{Supersedes: "x"}, model.Decision{Supersedes: "y"})...)
	add(entriesCommands(termEntries(), model.Term{}, model.Term{Status: model.Retired})...)
	return out
}

// retiredRuleCommand is the hint for a rule that is gone.
func retiredRuleCommand(string) string { return "" }

// entriesCommands is each command a list of entries can name: the one that
// adds an entry, the one that takes it away, and each field's.
func entriesCommands[T any](e entries[T], before, after T) []string {
	out := []string{e.added(probe), e.gone(probe)}
	for _, f := range e.fields {
		out = append(out, f.command(probe, before, after))
	}
	return out
}

// GuardEdit is every lifecycle field that differs between before, the book as
// it stands, and after, the book with the proposed edit made: a rule's fields,
// a rule added or gone, the bindings/ records, the exclusions, the history,
// and a source's or a term's fields, or one added or gone. None means
// the edit touches only prose, or no rulebook file. show is a value as the
// file shows it, "" when empty or absent: two values differ when their shows
// do. The caller gives it, as the context imports no encoder.
func GuardEdit(before, after model.Book, show func(any) string) []model.Guarded {
	var out []model.Guarded
	for _, p := range guardedParts() {
		out = append(out, p.diff(before, after, show)...)
	}
	return out
}

// guardedPart is one part of the book the guard compares, by its field of
// model.Book, and the lifecycle changes a hand edit makes in it.
type guardedPart struct {
	field string
	diff  func(before, after model.Book, show func(any) string) []model.Guarded
}

// guardedParts are the parts of the book whose lifecycle fields only a
// command changes, each written with its history entry: the one list the
// guard holds. A part of model.Book is here or in UnguardedParts, with why.
func guardedParts() []guardedPart {
	return []guardedPart{
		{"Rules", func(b, a model.Book, show func(any) string) []model.Guarded {
			return guardRules(b.Rules, a.Rules, show)
		}},
		{"BindingRecords", func(b, a model.Book, show func(any) string) []model.Guarded {
			return guardWhole(show, "bindings/", "records", opaque(b.BindingRecords), opaque(a.BindingRecords), bindingsCommand)
		}},
		{"Exclusions", func(b, a model.Book, show func(any) string) []model.Guarded {
			return guardWhole(show, "exclusions.yaml", "entries", b.Exclusions, a.Exclusions, exclusionsCommand)
		}},
		{"History", func(b, a model.Book, show func(any) string) []model.Guarded {
			return guardWhole(show, "history.jsonl", "entries", b.History, a.History, "")
		}},
		{"Sources", func(b, a model.Book, show func(any) string) []model.Guarded {
			return guardEntries(sourceEntries(), b.Sources, a.Sources, show)
		}},
		{"Terms", func(b, a model.Book, show func(any) string) []model.Guarded {
			return guardEntries(termEntries(), b.Terms, a.Terms, show)
		}},
		{"Decisions", func(b, a model.Book, show func(any) string) []model.Guarded {
			return guardEntries(decisionEntries(), b.Decisions, a.Decisions, show)
		}},
	}
}

// GuardedParts are the fields of model.Book the guard compares, in its order.
func GuardedParts() []string {
	var out []string
	for _, p := range guardedParts() {
		out = append(out, p.field)
	}
	return out
}

// UnguardedParts are the fields of model.Book the guard leaves to a file
// edit, each with why. An edit of one that breaks the book still leaves a
// finding, and a finding is refused.
func UnguardedParts() map[string]string {
	return map[string]string{
		"Identity":     "rulebook.yaml: init writes it once, migrate its format and release's yes its version and tested set; no command changes its name, owners or governance, so a hand edit is the only way",
		"Structure":    "structure.yaml: init writes it once and migrate its format; no command adds a layer or a kind yet",
		"Clashed":      "rules whose id another rule holds: the loader's finding, refused already",
		"Anchors":      "the guide's headings: prose (S59)",
		"Proposals":    "proposals/: propose is not built",
		"Translations": "translations/: prose (S59)",
		"RuleMaps":     "rulemap/: the author's declaration toward another rulebook; no command writes it, so a hand edit is the only way",
	}
}

// entryField is one lifecycle field of an entry of a list keyed by slug: its
// name as the file spells it, its value, and the command that changes it,
// "" when none does.
type entryField[T any] struct {
	name    string
	of      func(T) any
	command func(slug string, before, after T) string
}

// entries is a list of the book keyed by slug: the entity a history entry
// names, an entry's slug and lifecycle fields, and the commands that add one
// and take one away.
type entries[T any] struct {
	entity      string
	slug        func(T) string
	fields      []entryField[T]
	added, gone func(slug string) string
}

// sourceEntries are sources.yaml's: a source's kind, title, locator and
// attribution change only through source new and source edit, and a source
// goes only through source remove, each of which writes the history entry. verified is the day someone last read it, set by
// hand, and no command writes it.
func sourceEntries() entries[model.Source] {
	none := func(string, model.Source, model.Source) string { return "" }
	return entries[model.Source]{
		entity: "source",
		slug:   func(s model.Source) string { return s.Slug },
		fields: []entryField[model.Source]{
			{"kind", func(s model.Source) any { return s.Kind }, func(string, model.Source, model.Source) string { return "" }},
			{"title", func(s model.Source) any { return s.Title }, none},
			{"locator", func(s model.Source) any { return s.Locator }, none},
			{"attribution", func(s model.Source) any { return s.Attribution }, none},
		},
		added: func(string) string { return "" },
		gone:  func(string) string { return "" },
	}
}

// decisionEntries are decisions.yaml's: a decision is added
// only by decision new or decision supersede, which write its history entry,
// and its chain and citations change only by supersede, which records a new
// decision and marks the old one. A decision is never edited or deleted
// (S59); its title, text, rejected options, who and date are prose, and
// rewording is a plain file edit.
func decisionEntries() entries[model.Decision] {
	none := func(string, model.Decision, model.Decision) string { return "" }
	return entries[model.Decision]{
		entity: "decision",
		slug:   func(d model.Decision) string { return d.Slug },
		fields: []entryField[model.Decision]{
			{"supersedes", func(d model.Decision) any { return d.Supersedes }, none},
			{"superseded_by", func(d model.Decision) any { return d.SupersededBy }, none},
			{"cites", func(d model.Decision) any { return d.Cites }, none},
		},
		added: func(string) string { return "" },
		// a superseded decision stays in the file
		gone: func(string) string { return "" },
	}
}

// termEntries are terms.yaml's: a term's literal and status change only
// through term edit and term retire. The definition is prose (S59).
func termEntries() entries[model.Term] {
	none := func(string, model.Term, model.Term) string { return "" }
	return entries[model.Term]{
		entity: "term",
		slug:   func(t model.Term) string { return t.Slug },
		fields: []entryField[model.Term]{
			{"literal", func(t model.Term) any { return t.Literal }, none},
			{"status", func(t model.Term) any { return t.Status }, none},
		},
		added: func(string) string { return "" },
		// a retired term stays in the file
		gone: func(string) string { return "" },
	}
}

// guardEntries is every lifecycle change between the entries before and
// after, by slug: an entry added or gone, a field changed, and a slug held a
// number of times it was not held before, which the loader may let through
// and the guard does not.
func guardEntries[T any](e entries[T], before, after []T, show func(any) string) []model.Guarded {
	was, is := grouped(e.slug, before), grouped(e.slug, after)
	var out []model.Guarded
	for _, slug := range slugs(e.slug, after) {
		entity := e.entity + ":" + slug
		old, ok := was[slug]
		if !ok {
			out = append(out, model.Guarded{Entity: entity, Field: "slug", After: slug, Command: e.added(slug)})
			continue
		}
		now := is[slug]
		if len(old) != len(now) {
			out = append(out, model.Guarded{Entity: entity, Field: "slug", Before: count(len(old)), After: count(len(now)), Command: e.added(slug)})
		}
		for i := range min(len(old), len(now)) {
			out = append(out, guardFields(e, entity, slug, old[i], now[i], show)...)
		}
	}
	for _, slug := range slugs(e.slug, before) {
		if _, ok := is[slug]; !ok {
			out = append(out, model.Guarded{Entity: e.entity + ":" + slug, Field: "slug", Before: slug, Command: e.gone(slug)})
		}
	}
	return out
}

// guardFields is each lifecycle field of e that differs between two entries
// of one slug.
func guardFields[T any](e entries[T], entity, slug string, before, after T, show func(any) string) []model.Guarded {
	var out []model.Guarded
	for _, f := range e.fields {
		if b, a := show(f.of(before)), show(f.of(after)); b != a {
			out = append(out, model.Guarded{Entity: entity, Field: f.name, Before: b, After: a, Command: f.command(slug, before, after)})
		}
	}
	return out
}

// grouped is the entries of each slug, in their order.
func grouped[T any](slug func(T) string, in []T) map[string][]T {
	out := map[string][]T{}
	for _, x := range in {
		out[slug(x)] = append(out[slug(x)], x)
	}
	return out
}

// slugs is each slug of in once, in the order it first stands.
func slugs[T any](slug func(T) string, in []T) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range in {
		if s := slug(x); !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// Values is every lifecycle value of b, by entity and field, as show shows
// it: each rule's id, each of its lifecycle fields and each of its bindings by
// tool, target and key (bindingValues), each exclusion by its
// key with every record written under it, each bindings/ record's digest by
// its path, and each source and term by its slug with each of its lifecycle
// fields.
// A value absent or empty is left out. Two books hold the same lifecycle data
// when their values are equal, key by key, whatever order their lists are
// in. A merge's three-way rule is held over these: what
// GuardEdit sums up, a rule added as its id or a list as its count, is here
// in full. history.jsonl is left out: its lines are held byte for byte.
func Values(b model.Book, show func(any) string) map[string]model.Guarded {
	out := map[string]model.Guarded{}
	put := func(entity, field, value string) {
		if value != "" {
			out[entity+"\x00"+field] = model.Guarded{Entity: entity, Field: field, After: value}
		}
	}
	for _, r := range b.Rules {
		id := string(r.ID)
		put("rule:"+id, "id", id)
		for _, f := range ruleFields() {
			if f.name != "bindings" {
				put("rule:"+id, f.name, show(f.of(r)))
			}
		}
		bindingValues(r, show, put)
	}
	for _, k := range exclusionsByKey(b.Exclusions) {
		var v string
		if len(k.records) == 1 {
			v = show(k.records[0])
		} else {
			v = show(k.records)
		}
		put("exclusions.yaml", "the exclusion "+k.key, v)
	}
	for _, r := range b.BindingRecords {
		put("bindings/", r.Path, string(r.Digest))
	}
	entryValues(sourceEntries(), b.Sources, show, put)
	entryValues(termEntries(), b.Terms, show, put)
	entryValues(decisionEntries(), b.Decisions, show, put)
	return out
}

// bindingField is the field Values holds a binding under: its identity, the
// tool, target and key that bind, rebind and unbind name it by.
func bindingField(b model.Binding) string {
	return "binding " + b.Tool + " " + string(b.Target) + " " + b.Key
}

// bindingValues puts each binding of r by its identity (bindingField): the
// binding, or the list of them where the rule holds one identity more than
// once. So a merge holds the two sides' changes to different bindings of one
// rule each on its own, in whatever order the merged file lists them, and
// both sides changing one binding is still two values for one key.
func bindingValues(r model.Rule, show func(any) string, put func(entity, field, value string)) {
	by := map[string][]model.Binding{}
	for _, b := range r.Bindings {
		by[bindingField(b)] = append(by[bindingField(b)], b)
	}
	for f, bs := range by {
		if len(bs) == 1 {
			put("rule:"+string(r.ID), f, show(bs[0]))
		} else {
			put("rule:"+string(r.ID), f, show(bs))
		}
	}
}

// BindingCommand is the command that makes a change of a binding Values holds
// apart: none, as no command changes a binding by hand now. A change of a
// field that is no binding's names none either.
func BindingCommand(string, string, string, string) string { return "" }

// entryValues puts each entry of e by its slug: the slug, as itself or as
// the number of times it is held when that is more than once, and each
// lifecycle field, of every entry that holds the slug. A merge then holds a source's locator or a term's literal as it holds
// a rule's fields.
func entryValues[T any](e entries[T], in []T, show func(any) string, put func(entity, field, value string)) {
	by := grouped(e.slug, in)
	for _, slug := range slugs(e.slug, in) {
		entity := e.entity + ":" + slug
		held := by[slug]
		if len(held) == 1 {
			put(entity, "slug", slug)
		} else {
			put(entity, "slug", count(len(held)))
		}
		for _, f := range e.fields {
			vs := make([]string, len(held))
			for i, x := range held {
				vs[i] = show(f.of(x))
			}
			switch {
			case !slices.ContainsFunc(vs, func(v string) bool { return v != "" }):
				// empty on every entry is absent, as on one: a slug written
				// twice is the slug's own change, never a change of this field
			case len(vs) == 1:
				put(entity, f.name, vs[0])
			default:
				put(entity, f.name, show(vs))
			}
		}
	}
}

// keyed is the records of exclusions.yaml that share one key, in file order.
type keyed struct {
	key     string
	records []model.Exclusion
}

// exclusionsByKey groups the exclusions by key, overlay/rule/number. The
// loader keeps a key written twice and lists it as a finding (S4), and
// openExclusions reads every record of it, so a value holds every record
// under its key, never only the last: a record written above a lifted one
// is a change of that key's value.
func exclusionsByKey(es []model.Exclusion) []keyed {
	var out []keyed
	at := map[string]int{}
	for _, e := range es {
		key := fmt.Sprintf("%s/%s/%d", e.Overlay, e.Rule, e.Number)
		i, ok := at[key]
		if !ok {
			i = len(out)
			at[key] = i
			out = append(out, keyed{key: key})
		}
		out[i].records = append(out[i].records, e)
	}
	return out
}

func guardRules(before, after []model.Rule, show func(any) string) []model.Guarded {
	was := map[model.RuleID]model.Rule{}
	for _, r := range before {
		was[r.ID] = r
	}
	var out []model.Guarded
	seen := map[model.RuleID]bool{}
	for _, r := range after {
		id := string(r.ID)
		seen[r.ID] = true
		old, ok := was[r.ID]
		if !ok {
			out = append(out, model.Guarded{Entity: "rule:" + id, Field: "id", After: id, Command: newCommand})
			continue
		}
		for _, f := range ruleFields() {
			if b, a := show(f.of(old)), show(f.of(r)); b != a {
				out = append(out, model.Guarded{Entity: "rule:" + id, Field: f.name, Before: b, After: a, Command: f.command(id, old, r)})
			}
		}
	}
	for _, r := range before {
		if !seen[r.ID] {
			id := string(r.ID)
			out = append(out, model.Guarded{Entity: "rule:" + id, Field: "id", Before: id, Command: retiredRuleCommand(id)})
		}
	}
	return out
}

// guardWhole is one finding for a list that differs at all: its entries are
// lifecycle data whole, written only by the commands that record a change.
func guardWhole[T any](show func(any) string, entity, field string, before, after []T, command string) []model.Guarded {
	b, a := show(before), show(after)
	if b == a {
		return nil
	}
	return []model.Guarded{{Entity: entity, Field: field, Before: count(len(before)), After: count(len(after)), Command: command}}
}

// opaque is the records' paths and digests, which is all of them that a
// change can touch.
func opaque(rs []model.Opaque) [][2]string {
	out := make([][2]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, [2]string{r.Path, string(r.Digest)})
	}
	slices.SortFunc(out, func(x, y [2]string) int {
		if x[0] < y[0] {
			return -1
		}
		if x[0] > y[0] {
			return 1
		}
		return 0
	})
	return out
}

func count(n int) string { return model.Plural(n, "entry") }
