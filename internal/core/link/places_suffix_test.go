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
