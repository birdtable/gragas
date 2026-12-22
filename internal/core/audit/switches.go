package audit

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/ordered"
)

// Sets is how a tool's config switches its linters on and off, data the layer
// above hands in as it does the rest of a Counting. Default is the key path of
// the word that names a set, Unset the word an absent key means and Every the
// word whose set holds every name. Of is the names of each word's set: a word
// with no list there is a set that cannot be told. Enable and Disable are the
// key paths of the lists that add to the set and take from it.
type Sets struct {
	Default, Enable, Disable []string
	Unset, Every             string
	Of                       map[string][]string
}

// Switches is what one config switches on and off: the word of its set, the
// names it enables and disables, each with its line, and the lines a linter
// that is off may be held against. A config that was not read holds only the
// digest of its bytes.
type Switches struct {
	Path   string
	sets   *Sets
	rank   int // the config's place among the tool's names
	unread bool
	digest [digest.Size]byte
	word   string
	// gone is the config of the merge base that left, whose place this one
	// takes: "" for none.
	gone                              string
	enable, disable                   map[string]int
	wordLine, enableLine, lintersLine int
}

// SwitchesOf is the switches of f, nil when f is no config of a tool that has
// Sets. A JSON, YAML or TOML config is read; any other syntax, and a text that
// does not parse, is not; nor is a TOML one with no reader, toml.
func SwitchesOf(f Doc, tools []Counting, toml TOML) *Switches {
	name := path.Base(f.Path)
	for _, c := range tools {
		rank := slices.Index(c.Configs, name)
		if rank < 0 || c.Sets == nil {
			continue
		}
		s := &Switches{Path: f.Path, sets: c.Sets, rank: rank, digest: digest.Sum([]byte(f.Text))}
		s.unread = !s.read(name, f.Text, c.FoldKeys, toml)
		return s
	}
	return nil
}

// switchDoc is text as the mapping walk reads it, with the scalars that give
// a name its line where the syntax has them, and whether it could be read.
func switchDoc(name, text string, toml TOML) (any, []ordered.Scalar, bool) {
	switch path.Ext(name) {
	case ".yml", ".yaml", ".json":
		root, err := ordered.ParseYAML([]byte(text))
		if err != nil {
			return nil, nil, false
		}
		// With no scalars each name stands at its list's key.
		scalars, err := ordered.Scalars([]byte(text))
		if err != nil {
			scalars = nil
		}
		return root, scalars, true
	case ".toml":
		if toml == nil {
			return nil, nil, false
		}
		m, err := toml([]byte(text))
		if err != nil {
			return nil, nil, false
		}
		return orderedOf(m), nil, true
	default:
		return nil, nil, false
	}
}

// read fills s from text and says whether it could.
func (s *Switches) read(name, text string, fold bool, toml TOML) bool {
	root, scalars, read := switchDoc(name, text, toml)
	if !read {
		return false
	}
	nestDotted(root, fold, s.sets.Default, s.sets.Enable, s.sets.Disable)
	s.word = s.sets.Unset
	words := map[string]bool{}
	for _, at := range walk(root, s.sets.Default, fold) {
		if at.v == nil {
			continue
		}
		w, ok := at.v.(string)
		if !ok {
			return false
		}
		if w != "" {
			s.word, s.wordLine = strings.ToLower(w), at.line
			words[s.word] = true
		}
	}
	if len(words) > 1 {
		return false
	}
	if n := len(s.sets.Default); n > 1 {
		if at := walk(root, s.sets.Default[:n-1], fold); len(at) > 0 {
			s.lintersLine = at[0].line
		}
	}
	var ok bool
	if s.enable, s.enableLine, ok = switchList(root, s.sets.Enable, fold, scalars); !ok {
		return false
	}
	s.disable, _, ok = switchList(root, s.sets.Disable, fold, scalars)
	return ok
}

// switchList is the names of the list at p, each with its line, and the line of the
// list's key. A string is its comma-separated names, as the decoder of the
// tool's reader splits one.
func switchList(root any, p []string, fold bool, scalars []ordered.Scalar) (map[string]int, int, bool) {
	out := map[string]int{}
	key := 0
	for _, at := range walk(root, p, fold) {
		key = at.line
		switch v := at.v.(type) {
		case nil:
		case string:
			for n := range strings.SplitSeq(v, ",") {
				out[n] = at.line
			}
		case []any:
			next := 0
			for _, it := range v {
				n, ok := it.(string)
				if !ok {
					return nil, 0, false
				}
				var line int
				line, next = scalarLine(scalars, next, at.line, n)
				out[n] = line
			}
		default:
			return nil, 0, false
		}
	}
	return out, key, true
}

// orderedOf is a decoded TOML table as the mapping walk reads, with no lines.
func orderedOf(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return v
	}
	out := ordered.NewMap(0)
	for _, k := range sortedKeys(m) {
		out.Set(k, orderedOf(m[k]), 0)
	}
	return out
}

// runs says whether s runs the linter name, and whether that can be told.
func (s *Switches) runs(name string) (on, told bool) {
	if _, off := s.disable[name]; off {
		return false, true
	}
	if _, in := s.enable[name]; in || s.word == s.sets.Every {
		return true, true
	}
	set, told := s.sets.Of[s.word]
	return slices.Contains(set, name), told
}

// effective is the config the tool takes in each folder that has one: the
// first of its names that is there.
func effective(all []*Switches) map[string]*Switches {
	out := map[string]*Switches{}
	for _, s := range all {
		if s == nil {
			continue
		}
		dir := path.Dir(s.Path)
		if was := out[dir]; was == nil || s.rank < was.rank {
			out[dir] = s
		}
	}
	return out
}

// CheckSwitches holds the config of each folder against the merge base's: a
// linter that ran there and does not run now is a finding that names it and
// the line that switches it off. untold is a sentence for each folder where
// that cannot be told, which is no pass. A config that is gone is held against
// the one its folder takes now, and a new one against the one above it at the
// merge base; one with none above has nothing to be held against. A linter a shipped config of the same
// name disables is the preset's choice, not the project's.
func CheckSwitches(rules RepoRules, base, head, shipped []*Switches) (out []Finding, untold []string) {
	was, now := effective(base), effective(head)
	folders := map[string]bool{}
	for _, m := range []map[string]*Switches{was, now} {
		for dir := range m {
			folders[dir] = true
		}
	}
	for _, dir := range sortedKeys(folders) {
		b, h := pairAt(was, now, dir)
		switch {
		case b == nil || h.gone == "" && b.digest == h.digest:
		case b.unread:
			untold = append(untold, "which linters "+b.Path+" ran at the merge base could not be read, so none is held against it")
		case h.unread:
			untold = append(untold, "which linters "+h.Path+" runs could not be read, so none is held against the merge base")
		default:
			found, unsure := switchedOff(rules, b, h, shipped)
			out = append(out, found...)
			if unsure {
				untold = append(untold, fmt.Sprintf("the linters of the set %q or %q cannot be told, so whether %s switches one off cannot be told", b.word, h.word, h.Path))
			}
		}
	}
	return sorted(out), untold
}

// pairAt is the config of the merge base and the one of the head that the
// folder dir is held by, b nil when there is nothing to hold.
func pairAt(was, now map[string]*Switches, dir string) (b, h *Switches) {
	b, h = was[dir], now[dir]
	switch {
	case b == nil:
		// The folder took the config above it; one that is gone moved here.
		if up, at := above(was, dir); up != nil {
			if now[at] == nil {
				h = h.after(up.Path)
			}
			return up, h
		}
	case h == nil:
		if up, _ := above(now, dir); up != nil {
			return b, up.after(b.Path)
		}
		// No config is left, so the tool takes its default set.
		return b, &Switches{Path: b.Path, sets: b.sets, word: b.sets.Unset, gone: b.Path}
	}
	return b, h
}

// above is the config of the nearest folder over dir that has one, and that
// folder.
func above(m map[string]*Switches, dir string) (*Switches, string) {
	for dir != "." {
		dir = path.Dir(dir)
		if s := m[dir]; s != nil {
			return s, dir
		}
	}
	return nil, ""
}

// after is s taking the place of the config at gone.
func (s *Switches) after(gone string) *Switches {
	c := *s
	c.gone = gone
	return &c
}

// switchedOff is the findings of h against b, and whether a linter of either
// may have been switched off without it being told.
func switchedOff(rules RepoRules, b, h *Switches, shipped []*Switches) (out []Finding, unsure bool) {
	if b.word == h.word && sameNames(b.enable, h.enable) && sameNames(b.disable, h.disable) {
		return nil, false
	}
	seen := map[string]bool{}
	for _, m := range []map[string]int{b.enable, b.disable, h.enable, h.disable} {
		for n := range m {
			seen[n] = true
		}
	}
	for _, set := range h.sets.Of {
		for _, n := range set {
			seen[n] = true
		}
	}
	for _, n := range sortedKeys(seen) {
		ran, ranTold := b.runs(n)
		runs, runsTold := h.runs(n)
		switch {
		case ranTold && !ran, runsTold && runs, presetOff(shipped, h, n):
		case ranTold && runsTold:
			line, how := h.offAt(n)
			if h.gone != "" {
				how = h.gone + " is gone, and " + how
			}
			out = append(out, found(rules, KeyDebt, h.Path, line,
				"is a linter switched off: "+strings.Clone(n)+" ran at the merge base and does not run now ("+how+")"))
		case ranTold || runsTold || b.word != h.word:
			unsure = true
		}
	}
	slices.SortFunc(out, func(x, y Finding) int { return cmp.Or(cmp.Compare(x.Line, y.Line), cmp.Compare(x.Missing, y.Missing)) })
	return out, unsure
}

// sameNames says a and b hold the same names: a moved name is not a change.
func sameNames(a, b map[string]int) bool { return slices.Equal(sortedKeys(a), sortedKeys(b)) }

// presetOff says a shipped config of h's name disables n, and h does too.
func presetOff(shipped []*Switches, h *Switches, n string) bool {
	if _, off := h.disable[n]; !off {
		return false
	}
	return slices.ContainsFunc(shipped, func(s *Switches) bool {
		if s == nil || path.Base(s.Path) != path.Base(h.Path) {
			return false
		}
		_, off := s.disable[n]
		return off
	})
}

// offAt is the line of h that leaves n off, and how it does: the item that
// disables it, else the word of the set, else the enable list's key or, with
// none, the key that holds the lists.
func (h *Switches) offAt(n string) (int, string) {
	key := strings.Join(h.sets.Default, ".")
	if line, off := h.disable[n]; off {
		return line, strings.Join(h.sets.Disable, ".") + " names it"
	}
	if h.Path == h.gone {
		return 0, "no config is left that " + key + " could be read from"
	}
	if h.wordLine > 0 && h.word != h.sets.Unset {
		return h.wordLine, key + " is " + h.word
	}
	return cmp.Or(h.enableLine, h.lintersLine), strings.Join(h.sets.Enable, ".") + " no longer names it, and " + key + " does not hold it"
}
