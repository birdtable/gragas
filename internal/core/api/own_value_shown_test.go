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

// TestAnOrdinaryValueIsShownAsItIs: with no names list, the value and the
// options of a project's own entry are shown as the canonical JSON of what the
// plugin gave, byte for byte, for each kind a value has, and an entry with
// neither shows none.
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
			entry := plugin.Entry{Key: "k", On: true}
			if c.given != "" {
				v, err := canon.Decode([]byte(c.given))
				if err != nil {
					t.Fatal(err)
				}
				entry.Value, entry.Options = v, v
			}
			got, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := reads(w, root)
				p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
					if *in.Config[0].Data.Text == presetKeys {
						return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "a", On: true}}}, nil
					}
					return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "a", On: true}, entry}}, nil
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
			if own := shown.Own[0]; own.Value != c.want || own.Options != c.want {
				t.Errorf("the value is shown as %s and the options as %s, want %s", own.Value, own.Options, c.want)
			}
			if c.want == "" && strings.Contains(shown.Own[0].Msg, "value") {
				t.Errorf("check says a value where there is none: %s", shown.Own[0].Msg)
			}
		})
	}
}
