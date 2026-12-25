package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnOrdinaryValueIsShownAsItIs: with no names list, the value of a
// project's own line is shown as the canonical JSON of what the plugin gave,
// byte for byte, for each kind a value has, and a line with none shows none.
//
// Risk: a setting a person cannot find again in their file.
func TestAnOrdinaryValueIsShownAsItIs(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ given, want string }{
		"a string":        {`"src/**/*.go"`, `"src/**/*.go"`},
		"signs":           {`"a < b && c > d \u2028 \u00e9 \\ \" @scope/x"`, "\"a < b && c > d \u2028 \u00e9 \\\\ \\\" @scope/x\""},
		"an empty string": {`""`, `""`},
		"a whole number":  {`3`, `3`},
		"a fraction":      {`0.10`, `0.1`},
		"a small number":  {`0.0000001`, `1e-7`},
		"a bool":          {`false`, `false`},
		"a list":          {`["b", "a", 1]`, `["b","a",1]`},
		"an object":       {`{"min": 1, "deep": {"b": null, "a": [true]}}`, `{"deep":{"a":[true],"b":null},"min":1}`},
		"an empty object": {`{}`, `{}`},
		"a null":          {`null`, ``},
		"no value":        {``, ``},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var theirs canon.Value
			if c.given != "" {
				v, err := canon.Decode([]byte(c.given))
				if err != nil {
					t.Fatal(err)
				}
				theirs = v
			}
			got, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: ownAt, Line: 1, EndLine: 1, Rule: "k",
						Folders: []string{}, Verdict: plugin.VerdictExtra, Theirs: theirs}}}, nil
				}
				return p
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			shown := coreapi.MaskedProject(got)
			if len(shown.Own) != 1 {
				t.Fatalf("the project's own are %+v, want one", shown.Own)
			}
			if own := shown.Own[0]; own.Value != c.want {
				t.Errorf("the value is shown as %s, want %s", own.Value, c.want)
			}
			if c.want == "" && strings.Contains(shown.Own[0].Msg, "value") {
				t.Errorf("check says a value where there is none: %s", shown.Own[0].Msg)
			}
		})
	}
}
