package link

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// Told is book with the MembersAdd of each binding as says answers for its tool
// and key. book is not changed.
func Told(book model.Book, says func(tool, key string) []string) model.Book {
	book.Rules = slices.Clone(book.Rules)
	for i, r := range book.Rules {
		r.Bindings = slices.Clone(r.Bindings)
		for j, b := range r.Bindings {
			r.Bindings[j].MembersAdd = says(b.Tool, b.Key)
		}
		book.Rules[i] = r
	}
	return book
}

// Differing is whether two bindings of one tool's entry bring options or fills
// that differ: only then does what a plugin says of members_add decide a join,
// so only then is a plugin asked.
func Differing(bindings []model.Binding) bool {
	seen := map[[2]string]string{}
	for _, b := range bindings {
		if b.Severity == model.SeverityOff || b.Rung >= model.MaxRung {
			continue
		}
		at, brings := [2]string{b.Tool, b.Key}, stable([]any{ordered.Plain(b.Options), ordered.Plain(b.Fills)})
		if have, ok := seen[at]; ok && have != brings {
			return true
		}
		seen[at] = brings
	}
	return false
}

// JoinOptions is the options of several bindings of one entry as one. All hold
// the same keys, or there is no join: the engine knows no tool, and a key one
// leaves out may be what makes the tool ban everything it can. A value is equal
// whole, but for the objects of an option adds names, which join member by
// member, members of different names side by side and one of the same name equal
// whole; an empty one there joins no filled one, since it may ban everything.
// Where they
// do not join, the second result is the path of the first key that does not,
// its member's name after a dot. None of the arguments is changed.
func JoinOptions(adds []string, options ...map[string]any) (map[string]any, string) {
	out := map[string]any{}
	for i, o := range options {
		if i > 0 {
			if k := keyApart(options[0], o); k != "" {
				return nil, k
			}
		}
		for _, k := range canon.SortedKeys(o) {
			if clash := joinKey(out, k, ordered.Plain(o[k]), slices.Contains(adds, k)); clash != "" {
				return nil, clash
			}
		}
	}
	return out, ""
}

// keyApart is, in canon order, the first key one of a and b holds and the other
// does not.
func keyApart(a, b map[string]any) string {
	all := append(canon.SortedKeys(a), canon.SortedKeys(b)...)
	slices.SortFunc(all, canon.Compare)
	for _, k := range all {
		_, inA := a[k]
		_, inB := b[k]
		if inA != inB {
			return k
		}
	}
	return ""
}

// joinKey puts v, the value of one binding's key k, to what to holds of it.
// adds says that a member of a new name only adds there.
func joinKey(to map[string]any, k string, v any, adds bool) string {
	have, held := to[k]
	b, bObject := v.(map[string]any)
	if !held {
		if bObject {
			own := map[string]any{}
			for _, name := range canon.SortedKeys(b) {
				own[name] = b[name]
			}
			v = own
		}
		to[k] = v
		return ""
	}
	if stable(have) == stable(v) {
		return ""
	}
	a, aObject := have.(map[string]any)
	if !adds || !aObject || !bObject || len(a) == 0 || len(b) == 0 {
		return k
	}
	for _, name := range canon.SortedKeys(b) {
		if m, ok := a[name]; ok && stable(ordered.Plain(m)) != stable(ordered.Plain(b[name])) {
			return k + "." + name
		}
		a[name] = b[name]
	}
	return ""
}

// takingOptions is the options b brings to a join: an entry switched off takes
// none and is no part of it.
func takingOptions(b model.Binding) []map[string]any {
	if b.Severity == model.SeverityOff {
		return nil
	}
	return []map[string]any{b.Options}
}

// joinOf is JoinOptions over the bindings' options, and whether they join.
func joinOf(hs []held) (map[string]any, bool) {
	var options []map[string]any
	var of model.Binding
	for _, h := range hs {
		options, of = append(options, takingOptions(h.b)...), h.b
	}
	joined, clash := JoinOptions(of.MembersAdd, options...)
	return joined, clash == ""
}

// addsNothing is whether h's options join those of hs and put no key or member
// to them.
func addsNothing(hs []held, h held) bool {
	before, ok := joinOf(hs)
	if !ok {
		return false
	}
	after, ok := joinOf(append(slices.Clip(hs), h))
	return ok && stable(before) == stable(after)
}

// optionsDiffer is whether the bindings' options make a conflict: they do not
// join. A trial rule's may put a member of a new name beside those of the
// active rules, which the join leaves as they are; anything else it would
// change does not join (S8).
func optionsDiffer(hs []held) bool {
	_, ok := joinOf(hs)
	return !ok
}

// joinShipped gives each entry of one key the options of all their bindings
// joined: of one key at one target where the tool's presets are written by
// hand. options holds those of each entry's bindings. The chain leaves nothing
// that does not join.
func joinShipped(entries []Entry, options [][]map[string]any, byTarget bool) {
	all := map[joinPlace][]map[string]any{}
	for i, e := range entries {
		all[placeOf(e, byTarget)] = append(all[placeOf(e, byTarget)], options[i]...)
	}
	for i, e := range entries {
		if joined, clash := JoinOptions(e.Binding.MembersAdd, all[placeOf(e, byTarget)]...); clash == "" && stable(joined) != stable(e.Binding.Options) {
			entries[i].Binding.Options = joined
		}
	}
}

// Joined is b with the options of behind, the bindings that hold its entry,
// joined into it as a preset sets them; b itself where they do not join.
func Joined(b model.Binding, behind []model.Binding) model.Binding {
	if b.Severity == model.SeverityOff {
		return b
	}
	var options []map[string]any
	for _, o := range behind {
		options = append(options, takingOptions(o)...)
	}
	if joined, clash := JoinOptions(b.MembersAdd, options...); clash == "" && len(joined) > 0 {
		b.Options = joined
	}
	return b
}

// JoinedPreset is preset with the options of each entry joined with those of
// every other of its tool and key that the preset sets and
// whose rule is judged, asked by the entry's index in preset.
func JoinedPreset(preset []model.PresetEntry, byTarget []string, judged func(i int) bool) []model.PresetEntry {
	of := func(b model.Binding) [3]string {
		if slices.Contains(byTarget, b.Tool) {
			return [3]string{b.Tool, b.Key, string(b.Target)}
		}
		return [3]string{b.Tool, b.Key}
	}
	behind := map[[3]string][]model.Binding{}
	for i, e := range preset {
		if e.Excluded == nil && judged(i) {
			behind[of(e.Binding)] = append(behind[of(e.Binding)], e.Binding)
		}
	}
	out := slices.Clone(preset)
	for i, e := range out {
		if e.Excluded == nil {
			with := behind[of(e.Binding)]
			if !judged(i) {
				with = append(slices.Clip(with), e.Binding)
			}
			out[i].Binding = Joined(e.Binding, with)
		}
	}
	return out
}

// joinPlace is what entries share where their options are joined.
type joinPlace struct {
	key    string
	target model.TargetType
	side   int
}

func placeOf(e Entry, byTarget bool) joinPlace {
	p := joinPlace{key: e.Binding.Key, side: e.Side}
	if byTarget {
		p.target = e.Binding.Target
	}
	return p
}

// Narrowed is entries as one project is built and checked: the options of each
// are joined over the rules judged of its key, and of its target where
// byTarget, so a rule the project does not follow brings none. A binding with
// no options, as a place can leave one, is no part of the join. entries is not
// changed. Options that do not join are an error.
func Narrowed(judged func(model.RuleID) bool, entries []Entry, byTarget bool) ([]Entry, error) {
	all := map[joinPlace][]map[string]any{}
	for _, e := range entries {
		for _, b := range e.Bound {
			if judged(b.Rule) && len(b.Binding.Options) > 0 {
				all[placeOf(e, byTarget)] = append(all[placeOf(e, byTarget)], takingOptions(b.Binding)...)
			}
		}
	}
	out := slices.Clone(entries)
	for i, e := range out {
		if len(e.Bound) == 0 {
			continue
		}
		joined, clash := JoinOptions(e.Binding.MembersAdd, all[placeOf(e, byTarget)]...)
		switch {
		case clash != "":
			return nil, fmt.Errorf("the bindings of %s do not join: they differ at %s", e.Binding.Key, clash)
		case len(joined) == 0:
			if len(e.Binding.Options) > 0 {
				out[i].Binding.Options = nil
			}
		case stable(joined) != stable(e.Binding.Options):
			out[i].Binding.Options = joined
		}
	}
	return out, nil
}
