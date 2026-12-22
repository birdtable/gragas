package audit

import (
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// A tool that loads its config through viper splits a key at its dots, so
// "linters.default: none" is the nested key, and wins over one written nested.

// nestDotted writes each of paths that root holds as one key with dots at its
// nested place, over what stands there.
func nestDotted(root any, fold bool, paths ...[]string) {
	m, ok := root.(*ordered.Map)
	if !ok {
		return
	}
	for _, p := range paths {
		if len(p) < 2 {
			continue
		}
		joined := strings.Join(p, ".")
		for _, k := range m.Keys() {
			if k == joined || fold && strings.ToLower(k) == joined {
				v, _ := m.Get(k)
				nest(m, p, v, m.KeyLine(k), fold)
			}
		}
	}
}

// nest sets v at p below m, under every spelling of a step that is there.
func nest(m *ordered.Map, p []string, v any, line int, fold bool) {
	var here []string
	for _, k := range m.Keys() {
		if k == p[0] || fold && strings.ToLower(k) == p[0] {
			here = append(here, k)
		}
	}
	if len(here) == 0 {
		here = p[:1]
	}
	for _, k := range here {
		if len(p) == 1 {
			m.Set(k, v, line)
			continue
		}
		old, _ := m.Get(k)
		sub, ok := old.(*ordered.Map)
		if !ok {
			sub = ordered.NewMap(line)
			m.Set(k, sub, line)
		}
		nest(sub, p[1:], v, line, fold)
	}
}
