package model

// The texts of a private rulebook stay out of a project that is not marked
// private. A book is read, held to its digests, joined and compared whole;
// Shown is the one place its texts are held back, and what writes or prints a
// project's rulebook takes what Shown gives.

import (
	"slices"
	"strings"
)

// HeldText stands where a text was held back and an empty one would say
// something else, as of a binding's no_tool.
const HeldText = "a private rulebook's text"

// WholeBook is a rulebook with every text in it. Its book is reached through
// Shown, or through Unshown for what compares and never writes.
type WholeBook struct {
	book Book
	// hidden is what of book is a private rulebook's and no public one's.
	hidden hidden
}

// hidden are the entries of a book whose texts a project not marked private is
// not shown.
type hidden struct {
	rules                     map[RuleID]bool
	terms, sources, decisions map[string]bool
	// words are the texts of the vocabulary, by the text: a join keeps one
	// entry of an id, whichever book it is of.
	words map[string]bool
	// allows is that a book is private: its lines of allow are held back even
	// where it has nothing else to hide
	allows bool
}

// ShownBook is a rulebook as one project is shown it.
type ShownBook struct {
	Book
	// Held are the rules whose texts were held back.
	Held map[RuleID]bool `json:"-"`
	// Unchecked are the rules of Held with a binding that was left out because
	// its setting holds a text or it runs checker code of the rulebook: a tool that can't run without the text in its
	// file gets no file for it, and the rule is not checked here.
	Unchecked map[RuleID]bool `json:"-"`
	// Texts are the words of each rule of Held that were held back, by which a
	// file written before is known to hold them.
	Texts map[RuleID][]string `json:"-"`
}

// Whole is b with every text, private where its identity says so.
func Whole(b Book) WholeBook {
	w := WholeBook{book: b}
	if b.Identity.Private {
		w.hidden = allOf(b)
		w.hidden.allows = true
	}
	return w
}

// Unshown is the book with its texts, for what compares it with another or
// reads it in a rulebook's own repository. Nothing it gives is written or
// printed in a project.
func (w WholeBook) Unshown() Book { return w.book }

// Shown is the book as a project is shown it, marked being whether the
// project's pin says private.
func (w WholeBook) Shown(marked bool) ShownBook {
	out := ShownBook{Book: w.book, Held: map[RuleID]bool{}, Unchecked: map[RuleID]bool{}}
	if marked || w.hidden.empty() {
		return out
	}
	texts := map[RuleID][]string{}
	out.Texts = texts
	out.Rules = slices.Clone(out.Rules)
	for i, r := range out.Rules {
		if !w.hidden.rules[r.ID] {
			continue
		}
		out.Held[r.ID] = true
		texts[r.ID] = textsOf(r)
		var left bool
		if out.Rules[i], left = heldRule(r, texts[r.ID]); left {
			out.Unchecked[r.ID] = true
		}
	}
	w.shownEntries(&out)
	w.shownRecords(&out)
	w.shownVocabulary(&out)
	shownAllows(&out)
	return out
}

// shownAllows holds back the reason of each line of allow of a private
// rulebook, the base layers' lines with it.
func shownAllows(out *ShownBook) {
	held := func(lines []Allow) []Allow {
		lines = slices.Clone(lines)
		for i := range lines {
			lines[i].Reason = HeldText
		}
		return lines
	}
	out.Identity.Allow = held(out.Identity.Allow)
	out.Identity.Bases = slices.Clone(out.Identity.Bases)
	for i, b := range out.Identity.Bases {
		out.Identity.Bases[i].Allow = held(b.Allow)
	}
	out.Locks = slices.Clone(out.Locks)
	for i, l := range out.Locks {
		out.Locks[i].Allow = held(l.Allow)
	}
}

// shownEntries holds back the texts of what a hidden rule stands beside: the
// clashed rules, anchors, terms, sources and decisions.
func (w WholeBook) shownEntries(out *ShownBook) {
	out.Clashed = slices.Clone(out.Clashed)
	for i, r := range out.Clashed {
		if w.hidden.rules[r.ID] {
			out.Clashed[i], _ = heldRule(r, textsOf(r))
		}
	}
	anchors := map[RuleID]string{}
	for id, at := range out.Anchors {
		if !w.hidden.rules[id] {
			anchors[id] = at
		}
	}
	out.Anchors = anchors
	out.Terms = slices.Clone(out.Terms)
	for i, t := range out.Terms {
		if w.hidden.terms[t.Slug] {
			out.Terms[i].Definition, out.Terms[i].Literal = "", ""
		}
	}
	out.Sources = slices.Clone(out.Sources)
	for i, s := range out.Sources {
		if w.hidden.sources[s.Slug] {
			out.Sources[i] = Source{Slug: s.Slug, Kind: s.Kind}
		}
	}
	out.Decisions = slices.Clone(out.Decisions)
	for i, d := range out.Decisions {
		if w.hidden.decisions[d.Slug] {
			out.Decisions[i] = Decision{Slug: d.Slug, Date: d.Date, Supersedes: d.Supersedes, SupersededBy: d.SupersededBy}
		}
	}
}

// shownVocabulary holds back what a hidden book says of its places,
// dimensions and tags.
func (w WholeBook) shownVocabulary(out *ShownBook) {
	held := func(s string) string {
		if w.hidden.words[s] {
			return ""
		}
		return s
	}
	v := &out.Vocabulary
	v.Places = slices.Clone(v.Places)
	for i := range v.Places {
		v.Places[i].Line = held(v.Places[i].Line)
	}
	v.Dimensions = slices.Clone(v.Dimensions)
	for i := range v.Dimensions {
		v.Dimensions[i].Description = held(v.Dimensions[i].Description)
	}
	v.Tags = slices.Clone(v.Tags)
	for i := range v.Tags {
		v.Tags[i].Description = held(v.Tags[i].Description)
	}
}

// shownRecords holds back the reasons of the rows that name a hidden rule.
func (w WholeBook) shownRecords(out *ShownBook) {
	out.RuleMaps = slices.Clone(out.RuleMaps)
	for i, m := range out.RuleMaps {
		m.Rows = slices.Clone(m.Rows)
		for j, row := range m.Rows {
			if w.hidden.rules[row.Left] {
				m.Rows[j].Reason = ""
			}
		}
		out.RuleMaps[i] = m
	}
	// a history entry's words are free text that names what they like, so one
	// of a book with a hidden rule keeps none
	if len(w.hidden.rules) > 0 {
		out.History = slices.Clone(out.History)
		for i := range out.History {
			out.History[i].Reason, out.History[i].Changed = "", nil
		}
	}
}

// heldRule is r without its texts, and whether a binding of it was left out
// because its setting holds one or it runs the rulebook's own checker code.
func heldRule(r Rule, texts []string) (Rule, bool) {
	r.Statement, r.Reasoning, r.Held = "", nil, true
	r.Exemptions = slices.Clone(r.Exemptions)
	for i := range r.Exemptions {
		r.Exemptions[i].Reason = ""
	}
	r.Sources = slices.Clone(r.Sources)
	for i := range r.Sources {
		r.Sources[i].Where, r.Sources[i].Says = "", ""
	}
	if r.Replaces != nil {
		x := *r.Replaces
		x.Reason = ""
		r.Replaces = &x
	}
	var kept []Binding
	left := false
	for _, b := range r.Bindings {
		// a checker's code is a file of the rulebook that is not cut
		if b.Checker != "" || b.Rung < MaxRung && !plainText(b.Key, texts) || !plain(b.Value, texts) || !plain(b.Options, texts) || !plain(b.Fills, texts) {
			left = true
			continue
		}
		b.Reason, b.Misses, b.Remedy = "", "", ""
		if b.NoTool != "" {
			b.NoTool = HeldText
		}
		if b.Rung >= MaxRung {
			// the review question
			b.Key = HeldText
		}
		if b.Owner != nil {
			owner := *b.Owner
			owner.What = ""
			b.Owner = &owner
		}
		kept = append(kept, b)
	}
	r.Bindings = kept
	return r, left
}

// textsOf are the texts of r that a setting's value may not hold.
func textsOf(r Rule) []string {
	out := []string{r.Statement}
	if x := r.Reasoning; x != nil {
		out = append(out, x.Definition)
		out = append(out, x.Pros...)
		out = append(out, x.Cons...)
	}
	for _, e := range r.Exemptions {
		out = append(out, e.Reason)
	}
	if r.Replaces != nil {
		out = append(out, r.Replaces.Reason)
	}
	for _, s := range r.Sources {
		out = append(out, s.Says)
		// a place is often a tool's rule name, which a setting may hold
		if !plainText(s.Where, nil) {
			out = append(out, s.Where)
		}
	}
	for _, b := range r.Bindings {
		out = append(out, b.Reason, b.Misses, b.NoTool, b.Remedy)
		if b.Rung >= MaxRung {
			out = append(out, b.Key)
		}
		if b.Owner != nil {
			out = append(out, b.Owner.What)
		}
		// a setting that holds a sentence is left out, sentence and all
		for _, v := range []any{b.Value, b.Options, b.Fills} {
			out = sentences(out, v)
		}
	}
	return slices.DeleteFunc(out, func(s string) bool { return s == "" })
}

// sentences adds to out each string in v, keys included, that is no name.
func sentences(out []string, v any) []string {
	switch x := v.(type) {
	case string:
		if !plainText(x, nil) {
			out = append(out, x)
		}
	case []string:
		for _, s := range x {
			out = sentences(out, s)
		}
	case []any:
		for _, e := range x {
			out = sentences(out, e)
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			out = sentences(sentences(out, k), x[k])
		}
	}
	return out
}

// plain is whether the value v can be shown: every string in it, keys
// included, is a name or a pattern (plainText) and holds none of texts. A kind
// of value not known here is not plain. The kinds are those a reader of a
// binding gives.
func plain(v any, texts []string) bool {
	switch x := v.(type) {
	case nil, bool, int, int64, uint64, float64:
		return true
	case string:
		return plainText(x, texts)
	case []string:
		return !slices.ContainsFunc(x, func(s string) bool { return !plainText(s, texts) })
	case []any:
		return !slices.ContainsFunc(x, func(e any) bool { return !plain(e, texts) })
	case map[string]any:
		for k, e := range x {
			if !plainText(k, texts) || !plain(e, texts) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// PlainName is whether s is a name or a simple pattern, so no sentence.
func PlainName(s string) bool { return plainText(s, nil) }

// PlainValue is whether the setting v can be shown: every string in it, keys
// included, is a name or a simple pattern.
func PlainValue(v any) bool { return plain(v, nil) }

// plainText is whether s has only the signs of a name, a path or a simple
// pattern, is no address and holds none of texts. No blank and no backslash is
// among the signs, so no sentence passes.
func plainText(s string, texts []string) bool {
	const signs = "._-/@*:,!{}()[]|^$+?"
	for _, c := range s {
		letter := 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
		if !letter && (c < '0' || c > '9') && !strings.ContainsRune(signs, c) {
			return false
		}
	}
	return !strings.Contains(s, "://") && !slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(s, t) })
}

func (h hidden) empty() bool {
	return !h.allows && len(h.rules)+len(h.terms)+len(h.sources)+len(h.decisions)+len(h.words) == 0
}

// noneHidden hides nothing yet.
func noneHidden() hidden {
	return hidden{rules: map[RuleID]bool{}, terms: map[string]bool{}, sources: map[string]bool{}, decisions: map[string]bool{}, words: map[string]bool{}}
}

func addAll[K comparable](into, from map[K]bool) {
	for k := range from {
		into[k] = true
	}
}

func dropAll[K comparable](from, drop map[K]bool) {
	for k := range drop {
		delete(from, k)
	}
}

// allOf hides every entry of b.
func allOf(b Book) hidden {
	h := noneHidden()
	for _, r := range slices.Concat(b.Rules, b.Clashed) {
		h.rules[r.ID] = true
	}
	for _, t := range b.Terms {
		h.terms[t.Slug] = true
	}
	for _, s := range b.Sources {
		h.sources[s.Slug] = true
	}
	for _, d := range b.Decisions {
		h.decisions[d.Slug] = true
	}
	v := b.Vocabulary
	for _, p := range v.Places {
		h.words[p.Line] = true
	}
	for _, d := range v.Dimensions {
		h.words[d.Description] = true
	}
	for _, t := range v.Tags {
		h.words[t.Description] = true
	}
	delete(h.words, "")
	return h
}

// Joiner joins rulebooks and says what it writes each one's rule ids as, none
// where it keeps them.
type Joiner func(books []Book) (Book, []map[RuleID]RuleID, error)

// JoinWhole is join over books. An entry is hidden in the join where a private
// book holds it and no public one does: a rule shared with a public rulebook
// keeps its text. prefixes are what join writes before the sources and
// decisions of each book.
func JoinWhole(books []WholeBook, prefixes []string, join Joiner) (WholeBook, []map[RuleID]RuleID, error) {
	in := make([]Book, len(books))
	for i, b := range books {
		in[i] = b.book
	}
	out, ids, err := join(in)
	if err != nil {
		return WholeBook{}, nil, err
	}
	// what each book holds, under the names of the join
	named := func(i int) hidden {
		all := allOf(books[i].book)
		h := noneHidden()
		h.words = all.words
		// a join writes a later book's term under the book's name where an
		// earlier book defines its slug otherwise
		for _, t := range books[i].book.Terms {
			under := t
			under.Slug = prefixes[i] + t.Slug
			if slices.Contains(out.Terms, under) {
				h.terms[under.Slug] = true
				continue
			}
			h.terms[t.Slug] = true
		}
		for id := range all.rules {
			switch {
			case i >= len(ids) || ids[i] == nil:
				h.rules[id] = true
			case ids[i][id] != "":
				h.rules[ids[i][id]] = true
			default:
				// a clashed rule, which the join names by no id of ids
				h.rules[RuleID(prefixes[i])+id] = true
			}
		}
		for s := range all.sources {
			h.sources[prefixes[i]+s] = true
		}
		for s := range all.decisions {
			h.decisions[prefixes[i]+s] = true
		}
		return h
	}
	got, open := noneHidden(), noneHidden()
	for i, b := range books {
		h, into := named(i), open
		if b.book.Identity.Private {
			into = got
			got.allows = true
		}
		addAll(into.rules, h.rules)
		addAll(into.terms, h.terms)
		addAll(into.sources, h.sources)
		addAll(into.decisions, h.decisions)
		addAll(into.words, h.words)
	}
	dropAll(got.rules, open.rules)
	dropAll(got.terms, open.terms)
	dropAll(got.sources, open.sources)
	dropAll(got.decisions, open.decisions)
	dropAll(got.words, open.words)
	return WholeBook{book: out, hidden: got}, ids, nil
}
