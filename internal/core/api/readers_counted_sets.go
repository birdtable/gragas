package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/ordered"
)

// setsOf reads the row's sets, when it has one: the key paths default, enable
// and disable, the words unset and every, and of, the list of names of each
// set, held to the limits of a key path and of a value's text, and nothing
// else.
func setsOf(r *Reader, m *ordered.Map) error {
	v, ok := m.Get("sets")
	if !ok {
		return nil
	}
	c, isMap := v.(*ordered.Map)
	if !isMap || c.Len() != 6 {
		return errors.New("sets is not a mapping of default, enable, disable, unset, every and of")
	}
	s := &audit.Sets{Unset: c.Str("unset"), Every: c.Str("every"), Of: map[string][]string{}}
	for key, to := range map[string]*[]string{"default": &s.Default, "enable": &s.Enable, "disable": &s.Disable} {
		path, err := keysOf(c.List(key), "sets."+key)
		if err != nil {
			return err
		}
		*to = path
	}
	of, _ := c.Get("of")
	words, isMap := of.(*ordered.Map)
	if !isMap || !isValueText(s.Unset) || !isValueText(s.Every) {
		return errors.New("sets has no of mapping, or unset or every is not a word")
	}
	for _, word := range words.Keys() {
		list, _ := words.Get(word)
		items, isList := list.([]any)
		if !isList {
			return fmt.Errorf("sets.of.%s is not a list", word)
		}
		names := []string{}
		for _, it := range items {
			name, ok := it.(string)
			if !ok || !isExclusionKey(name) {
				return fmt.Errorf("sets.of.%s holds what is not a name", word)
			}
			names = append(names, name)
		}
		s.Of[word] = names
	}
	r.sets = s
	return nil
}
