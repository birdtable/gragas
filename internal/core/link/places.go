package link

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Place is one thing a project names about itself, with what the project gave
// for it: values, or named groups of them for a set.
type Place struct {
	Values []string
	Groups map[string][]string
	// Exempts is true where the rule does not hold in the place: unnamed, the
	// one item falls out and the entry holds everywhere.
	Exempts bool
	// One is true where the project names exactly one thing: an option or a
	// key takes its bare text, not a list.
	One bool
	// Sets is true where the place holds named groups, known too when nobody
	// named it: a fill names one of them, and no other place has any.
	Sets bool
	// Import answers the import path of the Go packages in a folder of the
	// project, for a fill that names the place with |imports. Nil where no
	// module can be read, and such a fill is then an error.
	Import func(folder string) (string, error)
	// Below is the folder the project lies in below the repository's root, for a
	// fill that names the place with |base-path.
	Below string
	// Unplaced is why Below cannot be told, and then a fill that needs it is
	// that error. Nil where Below is told.
	Unplaced error
	// Own is true where a set takes groups the project names beside the known
	// ones.
	Own bool
	// Known are the groups the release has of a set, named or not.
	Known []string
}

// Filled is a binding's options with its places filled. Waits are the places,
// and the groups as id.group of a set nobody named, the entry waits for, and
// then Options is nil. Omitted are the groups not named of a set that has
// others: what their spots stand in is left out, and the entry waits where no
// spot of a place that does not exempt is left, or where leaving them out takes an option whole or empties a
// mapping. A whole set has among them each group the release knows that it
// does not hold.
// Everywhere are those the entry holds in as anywhere else, since the project
// named none. Lets are the places it does not hold in, since the project named
// them.
type Filled struct {
	Options    map[string]any
	Waits      []string
	Everywhere []string
	Lets       []string
	Omitted    []string
}

// spot is one line of a binding's fills: where in the options, and what goes
// there. path is the pointer's steps; step is the key of a mapping or the
// number of an item below what is filled, field the field of that item, inner
// the number of an item of that field's list; "" for none.
type spot struct {
	path                          []string
	at, step, field, inner, place string
	// named is the place, or its group as id.group.
	named    string
	not, one bool
	// omitted is true for a group nobody named of a set that has others.
	omitted bool
	values  []string
	// all is true where the spot takes a whole set, sets its groups that have
	// values.
	all  bool
	sets map[string][]string
}

// Fill puts the values of places into options at the spots fills names, each a
// JSON pointer into the options to a place's id, a set's group as id.group,
// with "!" in front where each value is excluded, with |files or |imports
// behind where the tool takes a folder another way, and |base-path behind an
// excluded one where it takes it from the repository's root. A set that takes groups of
// the project's own is named by its bare id too: an option or a key takes the
// mapping of its groups. A pointer goes through
// mappings, at most five steps: a whole option or a key of a mapping takes the
// list; an item's values stand in its stead; a field of an item has the item
// stand once for each value; an item of a list in such a field has the values
// stand in its stead, and a list in an item left empty that way takes its key
// out, or its item where a group nobody named was one of its spots. A field
// goes the same way: alone where an exempting place nobody named would fill
// it, and with its item where a group nobody named would.
// A mapping reached that way that all fell out of is taken out too. options is
// not changed.
func Fill(options map[string]any, fills any, places map[string]Place) (Filled, error) {
	if fills == nil {
		return Filled{Options: options}, nil
	}
	lines, ok := fills.(map[string]any)
	if !ok {
		return Filled{}, errors.New("fills is no mapping")
	}
	out := Filled{}
	spots := make([]spot, 0, len(lines))
	given := false
	for _, at := range keysOf(lines) {
		s, place, err := spotOf(at, lines[at], places)
		if err != nil {
			return Filled{}, err
		}
		switch {
		case !s.empty():
			if place.Exempts {
				out.Lets = append(out.Lets, s.named)
			}
			given = given || !place.Exempts
		case place.Exempts:
			out.Everywhere = append(out.Everywhere, s.named)
		case place.Sets && !s.all && len(place.Groups) > 0:
			s.omitted = true
			out.Omitted = append(out.Omitted, s.named)
		default:
			out.Waits = append(out.Waits, s.named)
		}
		spots = append(spots, s)
	}
	// fixed options beside the spots hold nothing of the rule by themselves
	if !given {
		out.Waits, out.Omitted = append(out.Waits, out.Omitted...), nil
	}
	slices.Sort(out.Waits)
	slices.Sort(out.Everywhere)
	slices.Sort(out.Lets)
	slices.Sort(out.Omitted)
	out.Omitted = slices.Compact(out.Omitted)
	out.Waits, out.Everywhere, out.Lets = slices.Compact(out.Waits), slices.Compact(out.Everywhere), slices.Compact(out.Lets)
	if len(out.Waits) > 0 {
		return out, nil
	}
	filled, bare, err := put(options, spots)
	if bare && err == nil {
		out.Waits, out.Omitted = out.Omitted, nil
		return out, nil
	}
	out.Options = filled
	// said only of an entry that doesn't wait, so it takes no part in that
	out.Omitted = append(out.Omitted, unheld(spots, places)...)
	slices.Sort(out.Omitted)
	out.Omitted = slices.Compact(out.Omitted)
	return out, err
}

// unheld are the known groups, as id.group, that the whole sets of spots do not
// hold.
func unheld(spots []spot, places map[string]Place) (out []string) {
	for _, s := range spots {
		if !s.all {
			continue
		}
		for _, group := range places[s.place].Known {
			if len(s.sets[group]) == 0 {
				out = append(out, s.place+"."+group)
			}
		}
	}
	return out
}

// spotOf reads one line of fills.
func spotOf(at string, named any, places map[string]Place) (spot, Place, error) {
	text, ok := named.(string)
	if !ok {
		return spot{}, Place{}, fmt.Errorf("fills %s names no place", at)
	}
	s := spot{at: at}
	text, s.not = strings.CutPrefix(text, "!")
	text, suffix, suffixed := strings.Cut(text, "|")
	if err := knownSuffix(at, suffix, suffixed, s.not); err != nil {
		return spot{}, Place{}, err
	}
	id, group, grouped := strings.Cut(text, ".")
	s.place, s.named = id, text
	place, known := places[id]
	if !known {
		return spot{}, Place{}, fmt.Errorf("fills %s names the place %s, which the rulebook has not", at, id)
	}
	if s.not && !place.Exempts {
		return spot{}, Place{}, fmt.Errorf("fills %s excludes the place %s, which exempts nothing", at, id)
	}
	s.all = !grouped && place.Sets
	if !s.all && grouped != place.Sets || grouped && group == "" {
		return spot{}, Place{}, fmt.Errorf("fills %s names %s: a set of groups is filled by one of them, and no other place has any", at, text)
	}
	s.values, s.one = place.Values, place.One
	if grouped {
		s.values = place.Groups[group]
	}
	if s.all {
		if err := s.wholeAsked(place, id, suffix, suffixed); err != nil {
			return spot{}, Place{}, err
		}
		s.sets, s.values = wholeSet(place.Groups)
	}
	if err := s.takes(id, text); err != nil {
		return spot{}, Place{}, err
	}
	if suffixed {
		if err := s.suffix(suffix, place); err != nil {
			return spot{}, Place{}, err
		}
	}
	path, err := pathOf(at)
	if err != nil {
		return spot{}, Place{}, err
	}
	s.path = path
	return s, place, nil
}

// wholeAsked refuses what can't be said of a whole set, the place id: it is
// written from its groups, which neither an exclusion nor a suffix reaches.
func (s spot) wholeAsked(place Place, id, suffix string, suffixed bool) error {
	switch {
	case s.not:
		return fmt.Errorf("fills %s excludes a whole set, %s: only one group is excluded", s.at, id)
	case place.Exempts:
		return fmt.Errorf("fills %s names the whole set %s, which exempts: only a group of it is named", s.at, id)
	case place.One:
		return fmt.Errorf("fills %s names the whole set %s, whose groups take one value each: only a group of it is named", s.at, id)
	case suffixed:
		return fmt.Errorf("fills %s puts the suffix |%s on a whole set, %s: only one group takes a suffix", s.at, suffix, id)
	}
	return nil
}

// takes holds the values of the place id, named text, to what a place gives.
func (s spot) takes(id, text string) error {
	if s.one && len(s.values) > 1 {
		return fmt.Errorf("the place %s takes one value and has %d", id, len(s.values))
	}
	if slices.ContainsFunc(s.values, func(v string) bool { return v == "" || strings.HasPrefix(v, "!") }) {
		return fmt.Errorf("the place %s has a value that is empty or begins with an exclamation mark", text)
	}
	return nil
}

// pathOf is the steps of the pointer at, unescaped.
func pathOf(at string) ([]string, error) {
	parts := strings.Split(at, "/")
	if len(parts) < 2 || len(parts) > 6 || parts[0] != "" || slices.Contains(parts[1:], "") {
		return nil, fmt.Errorf("fills %s is no pointer to an option, a key, an item, an item's field or an item of its list, at most five steps down", at)
	}
	unescape := strings.NewReplacer("~1", "/", "~0", "~")
	out := make([]string, 0, len(parts)-1)
	for _, p := range parts[1:] {
		out = append(out, unescape.Replace(p))
	}
	return out, nil
}

// put is options with each spot filled. bare is true where an omitted group
// took an option or a mapping whole, or left one empty: the entry would forbid
// less than it says, down to nothing.
func put(options map[string]any, spots []spot) (out map[string]any, bare bool, err error) {
	return within(options, spots, 0)
}

// within is the mapping m, depth steps down the options, with spots filled.
func within(m map[string]any, spots []spot, depth int) (out map[string]any, bare bool, err error) {
	slices.SortStableFunc(spots, func(a, b spot) int { return cmp.Compare(a.path[depth], b.path[depth]) })
	out = cloned(m)
	for len(spots) > 0 {
		key := spots[0].path[depth]
		n := 1
		for n < len(spots) && spots[n].path[depth] == key {
			n++
		}
		group := spots[:n]
		spots = spots[n:]
		have, ok := out[key]
		if !ok {
			return nil, false, fmt.Errorf("fills %s names no option of the entry", group[0].at)
		}
		filled, left, emptied, err := under(have, group, depth)
		if err != nil {
			return nil, false, err
		}
		bare = bare || emptied
		if left {
			delete(out, key)
			continue
		}
		out[key] = filled
	}
	return out, bare, nil
}

// under is what stands at path[depth] with its spots filled: first those that
// go on through this mapping, then those that end at it. left is true where it
// is left out of what it stands in, bare as put says.
func under(have any, group []spot, depth int) (filled any, left, bare bool, err error) {
	m, mapping := have.(map[string]any)
	_, list := have.([]any)
	deep, here, err := parted(group, mapping, list, depth)
	if err != nil {
		return nil, false, false, err
	}
	omitted := slices.ContainsFunc(group, func(s spot) bool { return s.omitted })
	// a key a group takes from a mapping reached through another is a list the
	// entry says less without, whatever stands beside it
	bare = mapping && depth > 0 && slices.ContainsFunc(here, func(s spot) bool { return s.omitted })
	if len(deep) > 0 {
		sub, b, err := within(m, deep, depth+1)
		if err != nil {
			return nil, false, false, err
		}
		have, bare = sub, bare || b
	}
	if len(here) > 0 {
		if have, left, err = option(have, here); err != nil {
			return nil, false, false, err
		}
	}
	// a mapping reached through another is taken out when all of it fell out;
	// an option's own mapping of keys stays, empty
	m, mapping = have.(map[string]any)
	empty := mapping && len(m) == 0
	if empty && (depth > 0 || len(deep) > 0) {
		left = true
	}
	return have, left, bare || omitted && (left || empty), nil
}

// parted splits the spots of what stands at path[depth], a mapping, a list or
// neither, into those that go on through it and those that end at it, with their
// last steps.
func parted(group []spot, mapping, list bool, depth int) (deep, here []spot, err error) {
	for _, s := range group {
		switch {
		case mapping && len(s.path) > depth+2:
			deep = append(deep, s)
		case len(s.path) > depth+4 || len(s.path) > depth+3 && !list:
			return nil, nil, fmt.Errorf("fills %s goes on through what is no mapping", s.at)
		default:
			s.step, s.field, s.inner = "", "", ""
			if len(s.path) > depth+1 {
				s.step = s.path[depth+1]
			}
			if len(s.path) > depth+2 {
				s.field = s.path[depth+2]
			}
			if len(s.path) > depth+3 {
				s.inner = s.path[depth+3]
			}
			here = append(here, s)
		}
	}
	return deep, here, nil
}

// option is one option with its spots filled. left is true where it is left
// out of the entry: its place named nothing, or its list's items all fell out.
func option(have any, spots []spot) (filled any, left bool, err error) {
	s := spots[0]
	if have != nil && slices.ContainsFunc(spots, func(s spot) bool { return s.step == "" }) {
		return nil, false, fmt.Errorf("fills %s names a spot that is not null", s.at)
	}
	switch v := have.(type) {
	case map[string]any:
		filled, err = keyed(v, spots)
		return filled, false, err
	case []any:
		list, err := listed(v, spots)
		return list, len(list) == 0, err
	}
	if s.step != "" {
		return nil, false, fmt.Errorf("fills %s names an item or a key of what is no list and no mapping", s.at)
	}
	if have != nil || len(spots) > 1 {
		return nil, false, fmt.Errorf("fills %s names a spot that is not null", s.at)
	}
	if s.empty() {
		return nil, true, nil
	}
	return s.whole(), false, nil
}

// keyed is the mapping m with each spot's key filled like a whole option. A
// mapping whose keys all fell out stays, empty.
func keyed(m map[string]any, spots []spot) (map[string]any, error) {
	out := cloned(m)
	for _, s := range spots {
		have, ok := m[s.step]
		switch {
		case !ok || s.field != "":
			return nil, fmt.Errorf("fills %s names no key of the options", s.at)
		case have != nil:
			return nil, fmt.Errorf("fills %s names a spot that is not null", s.at)
		case s.empty():
			delete(out, s.step)
		default:
			out[s.step] = s.whole()
		}
	}
	return out, nil
}

// listed is list with its spots filled, the later items first, so that an
// item's number holds while the items after it grow.
func listed(list []any, spots []spot) ([]any, error) {
	if i := slices.IndexFunc(spots, func(s spot) bool { return s.all }); i >= 0 {
		return nil, fmt.Errorf("fills %s names a whole set, which only an option or a key takes", spots[i].at)
	}
	at := map[int][]spot{}
	var numbers []int
	for _, s := range spots {
		i, err := strconv.Atoi(s.step)
		if err != nil || strconv.Itoa(i) != s.step || i < 0 || i >= len(list) {
			return nil, fmt.Errorf("fills %s names no item of a list", s.at)
		}
		if at[i] == nil {
			numbers = append(numbers, i)
		}
		at[i] = append(at[i], s)
	}
	slices.Sort(numbers)
	for _, i := range slices.Backward(numbers) {
		in, err := stead(list[i], at[i])
		if err != nil {
			return nil, err
		}
		list = slices.Concat(list[:i], in, list[i+1:])
	}
	return list, nil
}

// keysOf are the keys of m, sorted.
func keysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// cloned is a copy of m one level deep.
func cloned(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for _, k := range keysOf(m) {
		out[k] = m[k]
	}
	return out
}

// whole is what an option or a key holds: the bare text where the place names
// one thing, else the list.
func (s spot) whole() any {
	switch {
	case s.all:
		return s.mapping()
	case s.one:
		return s.shown()[0]
	}
	return s.shown()
}

// shown are the spot's values as the options hold them.
func (s spot) shown() []any {
	out := make([]any, len(s.values))
	for i, v := range s.values {
		if s.not {
			v = "!" + v
		}
		out[i] = v
	}
	return out
}

// stead is what stands in the place of item, filled by the spots of group.
func stead(item any, group []spot) ([]any, error) {
	s := group[0]
	if s.field == "" {
		if len(group) > 1 || item != nil {
			return nil, fmt.Errorf("fills %s names an item that is not null", s.at)
		}
		return s.shown(), nil
	}
	fields, ok := item.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("fills %s names a field of an item that has none", s.at)
	}
	fields, group, emptied, err := inItem(fields, group)
	if err != nil {
		return nil, err
	}
	if len(group) == 0 {
		if emptied || len(fields) == 0 {
			return nil, nil
		}
		return []any{fields}, nil
	}
	return onFields(fields, group, emptied)
}

// onFields is the item of fields once for each value of the spots of group,
// which name a field each; none where emptied is true or a group nobody named
// is one of them. A field an exempting place nobody named would fill goes out
// alone, so what the item holds stays held, and an item with no key left goes.
func onFields(fields map[string]any, group []spot, emptied bool) ([]any, error) {
	s := group[0]
	for _, g := range group {
		if have, ok := fields[g.field]; g.field == "" || !ok || have != nil {
			return nil, fmt.Errorf("fills %s names a field that is not null", g.at)
		}
		if g.place != s.place {
			return nil, fmt.Errorf("fills %s and %s fill one item from two places", s.at, g.at)
		}
	}
	// an item with a field a group nobody named would fill, or with a list such a
	// group left empty, is left out whole
	if emptied || slices.ContainsFunc(group, func(g spot) bool { return g.omitted }) {
		return nil, nil
	}
	fields, group = unexempted(fields, group)
	if len(group) == 0 {
		if len(fields) == 0 {
			return nil, nil
		}
		return []any{fields}, nil
	}
	s = group[0]
	// two fields of one item take the same value of the one place; groups of a
	// set that differ would be two lists
	out := make([]any, len(s.values))
	for i := range s.values {
		one := cloned(fields)
		for _, g := range group {
			if !slices.Equal(g.values, s.values) {
				return nil, fmt.Errorf("fills %s and %s fill one item from two lists", s.at, g.at)
			}
			one[g.field] = g.shown()[i]
		}
		out[i] = one
	}
	return out, nil
}

// unexempted is the item of fields without the fields that the spots of group
// leave empty, and the spots that have values. An empty spot here is an
// exempting place's: a group's is omitted, and every other place waits.
func unexempted(fields map[string]any, group []spot) (map[string]any, []spot) {
	out := cloned(fields)
	var named []spot
	for _, g := range group {
		if g.empty() {
			delete(out, g.field)
		} else {
			named = append(named, g)
		}
	}
	return out, named
}

// inItem is the item of fields with the spots of group that name an item of a
// list in it filled, and the other spots of group, which name a field. emptied
// is true where such a list has no item left.
func inItem(fields map[string]any, group []spot) (out map[string]any, rest []spot, emptied bool, err error) {
	lists := map[string][]spot{}
	var names []string
	for _, g := range group {
		if g.inner == "" {
			rest = append(rest, g)
			continue
		}
		name := g.field
		if lists[name] == nil {
			names = append(names, name)
		}
		g.step, g.field, g.inner = g.inner, "", ""
		lists[name] = append(lists[name], g)
	}
	out = cloned(fields)
	for _, name := range names {
		at := lists[name][0].at
		have, held := fields[name]
		if !held {
			return nil, nil, false, fmt.Errorf("fills %s names a field that is not there", at)
		}
		list, ok := have.([]any)
		if !ok {
			return nil, nil, false, fmt.Errorf("fills %s goes on through what is no mapping", at)
		}
		filled, err := listed(list, lists[name])
		if err != nil {
			return nil, nil, false, err
		}
		out[name] = filled
		// a list left empty takes its item with it only where a group nobody
		// named was one of its spots; where an exempting place was, only the key
		// goes, so what the item holds stays held
		if len(filled) == 0 {
			if slices.ContainsFunc(lists[name], func(s spot) bool { return s.omitted }) {
				emptied = true
			} else {
				delete(out, name)
			}
		}
	}
	return out, rest, emptied, nil
}
