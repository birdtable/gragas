package coreapi_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAProjectsSkipsReachItsBuild: check builds with the pin's lines of skip as
// left_out and compares without the rules they leave out of a folder, naming in
// each entry compare is handed the rules behind it.
// Planted failure: the build is handed an empty left_out, or compare an entry
// that names no rule.
func TestAProjectsSkipsReachItsBuild(t *testing.T) {
	t.Parallel()
	const all, without = presetKeys + "d on\n", "b on {\"max\":3}\nc off\nd on\n"
	for name, c := range map[string]struct {
		line    string
		folders []string // nil where the line is not sent
		built   string   // what the plugin builds of it
		named   []string // the rules of each root entry, as compare is handed them
	}{
		"the whole project": {`{"rule": "go.errors.1","reason":"r"}`, []string{}, without, nil},
		"a folder":          {`{"rule": "go.errors.1", "in": ["legacy"],"reason":"r"}`, []string{"legacy"}, all, []string{"go.errors.1"}},
		"past its day":      {`{"rule": "go.errors.1", "until": "2026-01-01", "reason": "r", "owner": "o"}`, nil, all, []string{"go.errors.1"}},
	} {
		for on, have := range map[string]string{"the file as built": c.built, "the file of another pin": "a on\nz on\n"} {
			t.Run(name+", "+on, func(t *testing.T) {
				t.Parallel()
				var built []plugin.BuildRequest
				var compared []plugin.CompareRequest
				p := placedProject{
					own: "d on\n", have: have, skips: c.line, tags: `,"kind:cli","kind:service"`, bundle: oneStandinRule(t),
					install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
						p := reads(w, root)
						p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
							return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
						}
						p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
							built = append(built, in)
							return builtConf(c.built), nil
						}
						p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
							compared = append(compared, in)
							return plugin.CompareResponse{}, nil
						}
						return p
					},
					wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) { a.Today = func() string { return "2027-01-01" } },
				}
				got, _, err := p.check(t)
				if err != nil {
					t.Fatal(err)
				}
				if len(built) == 0 || len(compared) == 0 {
					t.Fatalf("built %d times and compared %d times: %q %+v", len(built), len(compared), placedSaid(got), got.NotChecked)
				}
				for _, in := range built {
					want := []plugin.RuleLeftOut{}
					if c.folders != nil {
						want = append(want, plugin.RuleLeftOut{Rule: "go.errors.1", Folders: c.folders})
					}
					if !reflect.DeepEqual(in.LeftOut, want) {
						t.Errorf("the build is handed left_out %+v, want %+v", in.LeftOut, want)
					}
				}
				for _, in := range compared {
					var named []string
					for _, pkg := range in.Packages {
						for _, e := range pkg.Entries {
							named = append(named, strings.Join(e.Rules, ","))
						}
					}
					if len(in.Packages) != 1 || !slices.Equal(named, c.named) {
						t.Errorf("compare is handed %+v, want entries at the root of the rules %q", in.Packages, c.named)
					}
				}
				said := placedSaid(got)
				for _, f := range got.Findings {
					said += "\n" + f.Msg
				}
				if stale := strings.Contains(said, placedAt); stale != (have != c.built) {
					t.Errorf("check says of the placed file: %v, want %v: %s", stale, have != c.built, said)
				}
				for _, want := range []string{"is out of date: the build writes another", "type gragas preset to place it again"} {
					if have != c.built && !strings.Contains(said, want) {
						t.Errorf("check does not say %q: %s", want, said)
					}
				}
			})
		}
	}
}

// oneStandinRule is oneGoRule with its rule binding standin's key a too.
func oneStandinRule(t *testing.T) func(string) string {
	t.Helper()
	one := oneGoRule(t)
	return func(book string) string {
		return strings.Replace(one(book), `{"tool": "gragas", "key": "directive"`,
			`{"tool": "standin", "key": "a", "target": "source", "severity": "error", "rung": 1, "run_point": "commit"},{"tool": "gragas", "key": "directive"`, 1)
	}
}
