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
		adds     bool   // the plugin reads a default beside the options that are set
		below    bool   // the read of the placed file holds a folder's value
		by       string // the one shape the case runs in, both where empty
		want     []string
	}{
		"a value":                          {form: value, config: func(f form) string { return "b on " + f.changed }},
		"options":                          {form: options, config: func(f form) string { return "b on " + f.changed }},
		"weaker":                           {form: value, config: func(f form) string { return "b on " + f.other }, want: []string{"b"}},
		"off":                              {form: value, config: func(form) string { return "b off" }, want: []string{"b"}},
		"another rule":                     {form: value, config: func(f form) string { return "b on " + f.changed + "\nc on 2" }, want: []string{"c"}},
		"a folder the line does not cover": {form: value, config: func(f form) string { return "b on " + f.changed }, line: `,"in":["sub"]`, want: []string{"b"}},
		"a folder the line covers":         {form: value, config: func(f form) string { return "b on " + f.release }, line: `,"in":["packages/a"]`, packaged: true},
		"a line past its review_by":        {form: value, config: func(f form) string { return "b on " + f.changed }, line: `,"review_by":"2000-01-01"`},
		// a plugin may print a rule's defaults beside what the config sets
		"options, the read adds a default":       {form: options, config: func(f form) string { return "b on " + f.changed }, adds: true, by: "the placed file"},
		"other options, the read adds a default": {form: options, config: func(f form) string { return "b on " + f.other }, adds: true, by: "the placed file", want: []string{"b"}},
		// the tool has one config, and its folder's value stands in it
		"a line below the one config": {form: value, config: func(f form) string { return "b on " + f.changed }, line: `,"in":["sub"]`, below: true, by: "the placed file"},
	} {
		// the config is the placed file the tool is run with, read by the
		// plugin, or a file a row of the readers table reads, which is compared
		// apart
		for _, by := range []string{"the placed file", "a row"} {
			// the placed file is one for the whole project
			if by == "the placed file" && c.packaged || c.by != "" && c.by != by {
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
					install: heldBy(placed, c.adds, c.below, preset, presetKeys+"b on "+f.changed+"\nc on 1\n"),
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

// heldBy is a stand-in that reads the placed file where placed is set, and the
// project's own where not. adds has its read print a default beside options
// that are set. It builds built of a value given for the whole project, and of
// one given for a folder only where below is set, else preset.
func heldBy(placed, adds, below bool, preset, built string) func(*porttest.World, model.Root) *porttest.StandinPlugin {
	return func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := reads(w, root)
		if placed {
			p = readsPlaced(w, root)
		}
		p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			if len(in.Config) == 0 {
				return plugin.EntriesResponse{}, nil
			}
			entries := valuedEntries(*in.Config[0].Data.Text)
			for _, e := range entries {
				if set, object := e.Options.(canon.Object); object && adds {
					set["def"] = canon.Int(1)
				}
			}
			return plugin.EntriesResponse{Entries: entries}, nil
		}
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			for _, row := range in.Changed {
				if len(row.Folders) == 0 || below {
					return builtConf(built), nil
				}
			}
			return builtConf(preset), nil
		}
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) { return plugin.CompareResponse{}, nil }
		w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
		return p
	}
}

// TestALinePastItsReviewByKeepsItsValue: the value of a line holds after the
// day to look at it again: the day is listed, and fails only where review_by is
// asked for.
// Planted failure: the line gives nothing once the day has passed, so the
// placed file gragas wrote is said to differ.
func TestALinePastItsReviewByKeepsItsValue(t *testing.T) {
	t.Parallel()
	const passed = "change of go.errors.9: its review_by 2000-01-01 has passed"
	preset, built := presetKeys+"b on 3\n", presetKeys+"b on 5\n"
	for name, c := range map[string]struct {
		asked            bool // the rulebook asks for review_by
		findings, listed []string
	}{
		"asked for by nobody": {listed: []string{passed}},
		"asked for":           {asked: true, findings: []string{passed + ", and the rulebook example asks for review_by"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{
				preset: preset, have: built,
				changes:  `{"rule":"go.errors.9","tool":"standin","key":"b","value":5,"reason":"r","review_by":"2000-01-01"}`,
				manifest: ownConfig(), wrap: readsScratch,
				bundle: func(book string) string {
					if c.asked {
						book = strings.Replace(book, `"identity": {`, `"identity": {"require": ["review_by"], `, 1)
					}
					return strings.Replace(boundStandin(t)(book), `"key": "a", "value": true`, `"key": "b", "value": 3`, 1)
				},
				install: heldBy(true, false, false, preset, built),
			}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, finding := range got.Findings {
				said = append(said, finding.Msg)
			}
			// the list of exceptions holds the change too
			listed := slices.DeleteFunc(slices.Clone(got.Exempt), func(s string) bool { return !strings.Contains(s, "review_by") })
			if !slices.Equal(said, c.findings) || !slices.Equal(listed, c.listed) {
				t.Errorf("check found %q and lists %q, want %q and %q", said, got.Exempt, c.findings, c.listed)
			}
		})
	}
}
