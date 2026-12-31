package release_test

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// books are two releases, a and b, of the files given, and the read of them.
func books(a, b map[string]string) ([]release.Part, func(model.Root, string) ([]byte, error)) {
	held := map[model.Root]map[string]string{"a": a, "b": b}
	part := func(name model.Root) release.Part {
		got := release.Fetched{Root: name}
		for at, text := range held[name] {
			got.List.Files = append(got.List.Files, release.Entry{Path: at, Digest: digest.Hex([]byte(text))})
		}
		return release.Part{Rulebook: string(name), Got: got}
	}
	return []release.Part{part("a"), part("b")}, func(root model.Root, at string) ([]byte, error) {
		return []byte(held[root][at]), nil
	}
}

// TestJoinedPresetsStandOnce: a preset two releases give is read from the one
// that says something, and two that say different things are refused. Risk: a
// project is built from one rulebook's inputs and the other's are dropped
// without a word.
func TestJoinedPresetsStandOnce(t *testing.T) {
	t.Parallel()
	const at = "presets/t/x.json"
	for name, c := range map[string]struct {
		a, b string
		from model.Root
	}{
		"the same bytes":        {`{"k":1}`, `{"k":1}`, "a"},
		"the same value":        {`{"k":1,"l":2}`, `{ "l": 2, "k": 1 }`, "a"},
		"the second empty":      {`{"k":1}`, `{}`, "a"},
		"the first empty":       {`{}`, `{"k":1}`, "b"},
		"both empty":            {`{}`, `{ }`, "a"},
		"a number and a string": {`{"k":1}`, `{"k":"1"}`, ""},
		"two values":            {`{"k":1}`, `{"k":2}`, ""},
		"no JSON":               {"k = 1", "k = 1 ", ""},
		"two values in a file":  {`{"k":1}`, `{"k":1} {}`, ""},
	} {
		parts, read := books(map[string]string{at: c.a, "rulebook.json": "a"}, map[string]string{at: c.b, "rulebook.json": "b"})
		got, err := release.Join(parts, read)
		_, clash := errors.AsType[*release.Clash](err)
		if clash != (c.from == "") || err != nil && !clash || got.At(at) != c.from {
			t.Errorf("%s: from %q, %v, want from %q", name, got.At(at), err, c.from)
		}
		if err == nil && (len(got.List.Files) != 1 || got.At("rulebook.json") != "") {
			t.Errorf("%s: the join lists %v", name, got.List.Files)
		}
	}
}

// TestJoinedPluginsAndCheckersAreOne: a plugin or a checker two releases hold
// is the same files, and each release's others are kept. Risk: a run takes one
// rulebook's version of a check for the other's.
func TestJoinedPluginsAndCheckersAreOne(t *testing.T) {
	t.Parallel()
	a := map[string]string{"plugins/p/1.0.0/p.wasm": "p1", "checkers/c/c.star": "c"}
	for name, c := range map[string]struct {
		b    map[string]string
		want string
	}{
		"the same":        {map[string]string{"plugins/p/1.0.0/p.wasm": "p1", "checkers/c/c.star": "c", "plugins/q/1.0.0/q.wasm": "q"}, ""},
		"two versions":    {map[string]string{"plugins/p/2.0.0/p.wasm": "p2"}, "the rulebooks a and b both hold the plugin p, and not the same one: a project runs one, so they release the same"},
		"two builds":      {map[string]string{"plugins/p/1.0.0/p.wasm": "other"}, "the rulebooks a and b both hold the plugin p, and not the same one: a project runs one, so they release the same"},
		"a checker apart": {map[string]string{"checkers/c/c.star": "c", "checkers/c/d.star": "d"}, "the rulebooks a and b both hold the checker c, and not the same one: a project runs one, so they release the same"},
	} {
		parts, read := books(a, c.b)
		got, err := release.Join(parts, read)
		said := ""
		if err != nil {
			said = err.Error()
		}
		if said != c.want {
			t.Errorf("%s: %q, want %q", name, said, c.want)
		}
		if err == nil && (got.At("plugins/q/1.0.0/q.wasm") != "b" || got.At("plugins/p/1.0.0/p.wasm") != "a" || len(got.List.Files) != 3) {
			t.Errorf("%s: the join lists %v", name, got.List.Files)
		}
	}
}
