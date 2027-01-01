package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// valuedEntries are entriesIn with what is no object read as an entry's value,
// as a plugin reads a setting that has one.
func valuedEntries(text string) []plugin.Entry {
	out := entriesIn(text)
	for i, e := range out {
		if _, options := e.Options.(canon.Object); !options {
			out[i].Value, out[i].Options = e.Options, nil
		}
	}
	return out
}

// TestCheckHoldsAConfigAgainstTheValueThePinsChangeGives: a config holds an
// entry against the value a line of the pin's change gives it, where the line's
// folders cover the config, and against the release's anywhere else.
// Planted failure: the config is held against the release's value, so the number
// gragas wrote is said to differ.
func TestCheckHoldsAConfigAgainstTheValueThePinsChangeGives(t *testing.T) {
	t.Parallel()
	type form struct{ binding, release, changed, other, line string }
	value := form{`"value": 3`, "3", "5", "9", `"value":5`}
	options := form{`"options": {"max": 3}`, `{"max":3}`, `{"max":5}`, `{"max":9}`, `"value":{"max":5}`}
	for name, c := range map[string]struct {
		form     form
		config   func(f form) string
		line     string // members added to the line
		packaged bool   // packages/a has a config of its own, with the changed value
		want     []string
	}{
		"a value":                          {form: value, config: func(f form) string { return "b on " + f.changed }},
		"options":                          {form: options, config: func(f form) string { return "b on " + f.changed }},
		"weaker":                           {form: value, config: func(f form) string { return "b on " + f.other }, want: []string{"b"}},
		"off":                              {form: value, config: func(form) string { return "b off" }, want: []string{"b"}},
		"another rule":                     {form: value, config: func(f form) string { return "b on " + f.changed + "\nc on 2" }, want: []string{"c"}},
		"a folder the line does not cover": {form: value, config: func(f form) string { return "b on " + f.changed }, line: `,"in":["sub"]`, want: []string{"b"}},
		"a folder the line covers":         {form: value, config: func(f form) string { return "b on " + f.release }, line: `,"in":["packages/a"]`, packaged: true},
		"a line past its review_by":        {form: value, config: func(f form) string { return "b on " + f.changed }, line: `,"review_by":"2000-01-01"`, want: []string{"b"}},
	} {
		// the config is the placed file the tool is run with, read by the
		// plugin, or a file a row of the readers table reads, which is compared
		// apart
		for _, by := range []string{"the placed file", "a row"} {
			// the placed file is one for the whole project
			if by == "the placed file" && c.packaged {
				continue
			}
			t.Run(name+", "+by, func(t *testing.T) {
				t.Parallel()
				f := c.form
				preset := presetKeys + "b on " + f.release + "\nc on 1\n"
				built := presetKeys + "b on " + f.changed + "\nc on 1\n"
				if c.packaged { // no line covers the root
					built = preset
				}
				files := map[string]string{"standin.yml": preset + c.config(f) + "\n"}
				if c.packaged {
					files["packages/a/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [go]\n")
					files["packages/a/standin.yml"] = preset + "b on " + f.changed + "\n"
				}
				row, placed, have := by == "a row", by == "the placed file", built
				if placed {
					have = preset + c.config(f) + "\n"
				}
				manifest, wrap := ownConfig(), readsScratch
				if row {
					manifest, wrap = nil, func(p *port.Ports, a *coreapi.ProjectAsk) {
						readsScratch(p, a)
						a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "standin", Files: []string{"standin.yml"}, Kind: "entries"})
					}
				}
				got, _, err := placedProject{
					preset: preset, have: have, files: files,
					changes:  `{"rule":"go.errors.9","tool":"standin","key":"b",` + f.line + `,"reason":"r"` + c.line + `}`,
					manifest: manifest, wrap: wrap,
					bundle: func(book string) string {
						book = boundStandin(t)(book)
						book = strings.Replace(book, `"key": "a", "value": true`, `"key": "b", `+f.binding, 1)
						return strings.Replace(book, `{"id": "go.errors.9"`, `{"id": "go.errors.10", "statement": "Hold that.", "strength": "must", "status": "active",
						"reasoning": {}, "origin": "authored", "scope": {"parts": ["go"]},
						"bindings": [{"tool": "standin", "target": "source", "key": "c", "value": 1, "severity": "error", "rung": 1, "run_point": "commit"}]},
						{"id": "go.errors.9"`, 1)
					},
					install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
						p := reads(w, root)
						if placed {
							p = readsPlaced(w, root)
						}
						p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
							if len(in.Config) == 0 {
								return plugin.EntriesResponse{}, nil
							}
							return plugin.EntriesResponse{Entries: valuedEntries(*in.Config[0].Data.Text)}, nil
						}
						p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf(built), nil }
						p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) { return plugin.CompareResponse{}, nil }
						w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
						return p
					},
				}.check(t)
				if err != nil {
					t.Fatal(err)
				}
				var said []string
				for _, finding := range got.Findings {
					for _, key := range []string{"b", "c"} {
						_, words, named := strings.Cut(finding.Msg, "(standin "+key+"): ")
						if named && (strings.Contains(words, "differs from the rulebook's rule") || strings.Contains(words, "is off") || strings.Contains(words, "is weaker than") || strings.HasPrefix(words, "not judged")) {
							said = append(said, key)
						}
					}
				}
				slices.Sort(said)
				if !slices.Equal(slices.Compact(said), c.want) {
					t.Errorf("the entries found are %v, want %v; findings %+v rows %+v", said, c.want, got.Findings, got.NotChecked)
				}
			})
		}
	}
}
