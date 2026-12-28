package link

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// JoinOptions is the options of several bindings of one entry as one. All hold
// the same keys, or there is no join: the engine knows no tool, and a key one
// leaves out may be what makes the tool ban everything it can. Under a key two
// objects join member by member, members of different names side by side and
// one of the same name equal whole; any other value is equal whole. Where they
// do not join, the second result is the path of the first key that does not,
// its member's name after a dot. None of the arguments is changed.
func JoinOptions(options ...map[string]any) (map[string]any, string) {
	out := map[string]any{}
	for i, o := range options {
		if i > 0 {
			if k := keyApart(options[0], o); k != "" {
				return nil, k
			}
		}
		for _, k := range canon.SortedKeys(o) {
			if clash := joinKey(out, k, ordered.Plain(o[k])); clash != "" {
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
func joinKey(to map[string]any, k string, v any) string {
	have, held := to[k]
	a, aObject := have.(map[string]any)
	b, bObject := v.(map[string]any)
	if bObject && !held {
		a, aObject, held = map[string]any{}, true, true
		to[k] = a
	}
	switch {
	case !held:
		to[k] = v
	case aObject && bObject:
		for _, name := range canon.SortedKeys(b) {
			if m, ok := a[name]; ok && stable(ordered.Plain(m)) != stable(ordered.Plain(b[name])) {
				return k + "." + name
			}
			a[name] = b[name]
		}
	case stable(have) != stable(v):
		return k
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
	for _, h := range hs {
		options = append(options, takingOptions(h.b)...)
	}
	joined, clash := JoinOptions(options...)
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
// join, or a trial rule's put something to an active rule's, which would let a
// trial take an active check's place (S8).
func optionsDiffer(hs []held) bool {
	all, ok := joinOf(hs)
	if !ok {
		return true
	}
	active := having(hs, func(h held) bool { return !h.trial() })
	if len(active) == 0 || len(active) == len(hs) {
		return false
	}
	own, _ := joinOf(active)
	return stable(own) != stable(all)
}

// joinShipped gives each entry of one key the options of all their bindings
// joined: of one key at one target where the tool's presets are written by
// hand. options holds those of each entry's bindings. The chain leaves nothing
// that does not join.
func joinShipped(entries []Entry, options [][]map[string]any, byTarget bool) {
	type place struct {
		key    string
		target model.TargetType
	}
	of := func(b model.Binding) place {
		if byTarget {
			return place{b.Key, b.Target}
		}
		return place{key: b.Key}
	}
	all := map[place][]map[string]any{}
	for i, e := range entries {
		all[of(e.Binding)] = append(all[of(e.Binding)], options[i]...)
	}
	for i, e := range entries {
		if joined, clash := JoinOptions(all[of(e.Binding)]...); clash == "" && stable(joined) != stable(e.Binding.Options) {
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
	if joined, clash := JoinOptions(options...); clash == "" && len(joined) > 0 {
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

// Narrowed is entries as one project is built and checked: the options of each
// are joined over the rules judged of its key, and of its target where
// byTarget, so a rule the project does not follow brings none. A binding with
// no options, as a place can leave one, is no part of the join. entries is not
// changed. Options that do not join are an error.
func Narrowed(judged func(model.RuleID) bool, entries []Entry, byTarget bool) ([]Entry, error) {
	of := func(b model.Binding) [2]string {
		if byTarget {
			return [2]string{b.Key, string(b.Target)}
		}
		return [2]string{b.Key}
	}
	all := map[[2]string][]map[string]any{}
	for _, e := range entries {
		for _, b := range e.Bound {
			if judged(b.Rule) && len(b.Binding.Options) > 0 {
				all[of(e.Binding)] = append(all[of(e.Binding)], takingOptions(b.Binding)...)
			}
		}
	}
	out := slices.Clone(entries)
	for i, e := range out {
		if len(e.Bound) == 0 {
			continue
		}
		joined, clash := JoinOptions(all[of(e.Binding)]...)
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
