package link

// wholeSet is the groups of a set that have values, and all their values, for
// a spot that takes the set whole.
func wholeSet(groups map[string][]string) (sets map[string][]string, values []string) {
	sets = map[string][]string{}
	for name, in := range groups {
		if len(in) > 0 {
			sets[name] = in
			values = append(values, in...)
		}
	}
	return sets, values
}

// empty is true where the spot's place named nothing for it.
func (s spot) empty() bool { return len(s.values) == 0 }

// mapping is what an option or a key holds of a whole set: each group's paths
// by its name.
func (s spot) mapping() map[string]any {
	out := make(map[string]any, len(s.sets))
	for name, in := range s.sets {
		out[name] = spot{values: in}.shown()
	}
	return out
}
