package gomod_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/gomod"
	"github.com/birdtable/gragas/internal/model"
)

// TestRequiresTakesTheReplaceThatApplies gives one require and the replace lines beside it.
//
// Risk: a module that is not the one built is asked after, or the one built never is.
func TestRequiresTakesTheReplaceThatApplies(t *testing.T) {
	t.Parallel()
	from := func(in string, src model.RequirementSource) model.Requirement {
		return model.Requirement{Name: "a.test/b", Version: "v1.2.0", InPlace: in, Replaced: true, From: src}
	}
	own := model.Requirement{Name: "a.test/b", Version: "v1.2.0", From: model.FromRegistry}
	for name, c := range map[string]struct {
		replaces string
		want     model.Requirement
	}{
		"none":                       {"", own},
		"for every version":          {"replace a.test/b => c.test/d v1.0.0\n", from("c.test/d", model.FromRegistry)},
		"for this version":           {"replace a.test/b v1.2.0 => c.test/d v1.0.0\n", from("c.test/d", model.FromRegistry)},
		"for another version":        {"replace a.test/b v1.1.0 => c.test/d v1.0.0\n", own},
		"of another module":          {"replace a.test/c => c.test/d v1.0.0\n", own},
		"its own before every other": {"replace a.test/b => ../b\nreplace a.test/b v1.2.0 => c.test/d v1.0.0\n", from("c.test/d", model.FromRegistry)},
		"by itself at a version":     {"replace a.test/b => a.test/b v1.3.0\n", from("", model.FromRegistry)},
		"by a folder":                {"replace a.test/b => ../b\n", from("", model.FromFolder)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok, err := gomod.Reader{}.Requires("svc/go.mod", []byte("module x\n\nrequire a.test/b v1.2.0\n\n"+c.replaces))
			if err != nil || !ok || !slices.Equal(got.Requires, []model.Requirement{c.want}) {
				t.Errorf("got %+v, %t, %v, want %+v", got, ok, err, c.want)
			}
		})
	}
}

// TestRequiresAnswersNoOwnPathThatIsNoModules gives a go.mod its own path. Go reads one that nothing can require.
//
// Risk: an address with a login in the place of a module's path is handed on as a name.
func TestRequiresAnswersNoOwnPathThatIsNoModules(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ line, want string }{
		"a path":             {"module a.test/b\n", "a.test/b"},
		"one word":           {"module x\n", "x"},
		"a path in quotes":   {"module \"a.test/b\"\n", "a.test/b"},
		"an address":         {"module \"https://bot:token@example.com/b\"\n", ""},
		"a colon":            {"module \"a:b\"\n", ""},
		"no line that names": {"go 1.24\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok, err := gomod.Reader{}.Requires("svc/go.mod", []byte(c.line))
			if err != nil || !ok || got.Name != c.want {
				t.Errorf("got %+v, %t, %v, want the name %q", got, ok, err, c.want)
			}
		})
	}
}

// TestRequiresRefusesAGoModByItsPlaceAlone holds each refusal to its words, whole.
//
// Risk: an error repeats a private module's name, or a file that is not read whole reads as one with no requirement.
func TestRequiresRefusesAGoModByItsPlaceAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ data, want string }{
		"a line that is none":        {"module x\n\nsecret.test/a v1.0.0\n", "svc/go.mod: line 3 is not a go.mod's"},
		"a require go refuses":       {"module x\n\nrequire secret/a v1.0.0\n", "svc/go.mod: not a go.mod that go takes"},
		"a replace go refuses":       {"module x\n\nrequire a.test/b v1.0.0\n\nreplace a.test/b => secret/a v1.0.0\n", "svc/go.mod: a replace names a module go refuses"},
		"one byte more than is read": {strings.Repeat("/", over), "svc/go.mod: too large to read (over 8388608 bytes)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok, err := gomod.Reader{}.Requires("svc/go.mod", []byte(c.data))
			if err == nil || err.Error() != c.want || ok || got.Requires != nil {
				t.Errorf("got %+v, %t, %v, want %q", got, ok, err, c.want)
			}
		})
	}
}
