package link

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func layersOf(values ...string) map[string]Place {
	return Importing(map[string]Place{
		"layers": {Sets: true, Groups: map[string][]string{"core": values}},
		"tests":  {Exempts: true, Values: []string{"t/**"}},
	}, func(folder string) (string, error) { return "m/" + folder, nil })
}

func TestASuffixPutsAFolderInTheFormTheToolTakes(t *testing.T) {
	t.Parallel()
	options := map[string]any{"files": []any{nil}, "deny": []any{map[string]any{"pkg": nil, "desc": "no"}}}
	fills := map[string]any{"/files/0": "layers.core|files", "/deny/0/pkg": "layers.core|imports"}
	got, err := Fill(options, fills, layersOf("internal/core/**"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"files": []any{"**/internal/core/**"},
		"deny": []any{
			map[string]any{"pkg": "m/internal/core$", "desc": "no"},
			map[string]any{"pkg": "m/internal/core/", "desc": "no"},
		},
	}
	if !reflect.DeepEqual(got.Options, want) {
		t.Fatalf("filled %v, want %v", got.Options, want)
	}
}

func TestASuffixRefusesWhatItCannotSay(t *testing.T) {
	t.Parallel()
	refused := func(places map[string]Place, named, say string) {
		t.Helper()
		_, err := Fill(map[string]any{"a": nil}, map[string]any{"/a": named}, places)
		if err == nil || !strings.Contains(err.Error(), say) {
			t.Errorf("%s: err = %v, want one with %q", named, err, say)
		}
	}
	for _, v := range []string{"internal/core", "internal/core/*.go", "internal/*/**", "**", "./a/**", "../a/**", "/a/**"} {
		refused(layersOf(v), "layers.core|files", "is no folder/**")
		refused(layersOf(v), "layers.core|imports", "is no folder/**")
	}
	refused(layersOf("a/**"), "layers.core|import", "neither |files nor |imports")
	refused(layersOf("a/**"), "layers.core|", "neither |files nor |imports")
	refused(layersOf("a/**"), "!tests|files", "a suffix goes on no excluded place")
	own := map[string]Place{"layers": {Sets: true, Own: true, Groups: map[string][]string{"core": {"a/**"}}}}
	refused(own, "layers|files", "on a whole set, layers: only one group takes a suffix")
	refused(own, "layers|imports", "on a whole set, layers: only one group takes a suffix")
	refused(map[string]Place{"layers": {Sets: true, Groups: map[string][]string{"core": {"a/**"}}}}, "layers.core|imports", "no module is read here")
	refused(Importing(layersOf("a/**"), func(string) (string, error) { return "", errors.New("no go.mod") }), "layers.core|imports", "no go.mod")
}

// TestAnExcludedFolderIsWrittenFromTheRootForAnAbsolutePathTool: |base-path
// lets go of the named folder of the project alone, below the repository's
// root, and of nothing where nobody named the place.
func TestAnExcludedFolderIsWrittenFromTheRootForAnAbsolutePathTool(t *testing.T) {
	t.Parallel()
	options := map[string]any{"files": []any{"$all", nil}}
	places := func(values ...string) map[string]Place {
		return map[string]Place{"tests": {Exempts: true, Values: values}}
	}
	filled := func(p map[string]Place, named string) any {
		t.Helper()
		got, err := Fill(options, map[string]any{"/files/1": named}, p)
		if err != nil {
			t.Fatalf("%s: %v", named, err)
		}
		return got.Options["files"]
	}
	for _, c := range []struct{ name, folder, from string }{
		{"at the root", "", ""}, {"a dot is the root", ".", ""}, {"one folder down", "svc", "svc/"}, {"two folders down", "a/svc", "a/svc/"},
	} {
		folder, from := c.folder, c.from
		got := filled(Standing(places("internal/store/**", "app/**"), folder), "!tests|base-path")
		want := []any{"$all", "!${base-path}/" + from + "internal/store/**", "!${base-path}/" + from + "app/**"}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("a project in %q: filled %v, want %v", folder, got, want)
		}
	}
	if got, want := filled(places(), "!tests|base-path"), filled(places(), "!tests"); !reflect.DeepEqual(got, want) {
		t.Errorf("a place nobody named: %v, want as without the suffix, %v", got, want)
	}
}

func TestTheRootSuffixRefusesWhatItCannotSay(t *testing.T) {
	t.Parallel()
	refused := func(places map[string]Place, named, say string) {
		t.Helper()
		_, err := Fill(map[string]any{"a": nil}, map[string]any{"/a": named}, places)
		if err == nil || !strings.Contains(err.Error(), say) {
			t.Errorf("%s: err = %v, want one with %q", named, err, say)
		}
	}
	const only = "a suffix for an excluded place only: a place that is not excluded takes |files"
	refused(layersOf("a/**"), "layers.core|base-path", only)
	refused(layersOf("a/**"), "tests|base-path", only)
	refused(layersOf("a/**"), "!tests|files", "a suffix goes on no excluded place")
	refused(layersOf("a/**"), "!tests|imports", "a suffix goes on no excluded place")
	refused(layersOf("a/**"), "!tests|root", "neither |files nor |imports")
	for _, v := range []string{"internal/core", "a/*.go", "**", "./a/**", "../a/**", "/a/**", "a[1]/**"} {
		refused(map[string]Place{"tests": {Exempts: true, Values: []string{v}}}, "!tests|base-path", "is no folder/**")
	}
	// a folder of the project that a glob would read as more than its name
	for _, folder := range []string{"s[vw]c", "svc*", "a{b,c}", `a\b`, "s?c"} {
		refused(Standing(layersOf("a/**"), folder), "!tests|base-path", "the project's folder")
	}
}

// TestAPlaceNamedIsReadWithoutItsMarks: the place of a line, however it is
// written.
func TestAPlaceNamedIsReadWithoutItsMarks(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"views", "!views", "views|files", "!views|base-path"} {
		if got := PlaceNamed(line); got != "views" {
			t.Errorf("%s names %q", line, got)
		}
	}
}
