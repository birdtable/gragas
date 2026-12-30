package audit_test

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnOutsideExceptionIsReachedByASourceFile: an entry of a tool is off
// outside src. Risk: a README read as a source file the tool no longer checks,
// or an answer for a tool with no list of source files that got weaker.
// Planted failure: every tracked file reaches it, or a tool with no list has
// no source files.
func TestAnOutsideExceptionIsReachedByASourceFile(t *testing.T) {
	t.Parallel()
	off := false
	for name, c := range map[string]struct {
		tool    string
		except  plugin.Except
		sources []string
		paths   []string
		want    int
	}{
		"no source file outside":  {"t", plugin.Except{Outside: []string{"src/**"}, On: &off}, []string{"*.ts"}, []string{"README.md", "package.json"}, 0},
		"a source file outside":   {"t", plugin.Except{Outside: []string{"src/**"}, On: &off}, []string{"*.ts"}, []string{"README.md", "lib/x.ts"}, 1},
		"a path pattern":          {"t", plugin.Except{Outside: []string{"src/**"}, On: &off}, []string{"lib/**"}, []string{"lib/x.ts"}, 1},
		"a list no one reads":     {"t", plugin.Except{Outside: []string{"src/**"}, On: &off}, []string{"["}, []string{"README.md"}, 1},
		"files are not narrowed":  {"t", plugin.Except{Files: []string{"*.md"}, On: &off}, []string{"*.ts"}, []string{"README.md"}, 1},
		"eslint's names no list":  {"eslint", plugin.Except{Files: []string{"gen/**"}, On: &off}, nil, []string{"gen/x.js"}, 1},
		"stylelint's names none":  {"stylelint", plugin.Except{Files: []string{"gen/**"}, On: &off}, nil, []string{"gen/x.css"}, 1},
		"an outside with no list": {"eslint", plugin.Except{Outside: []string{"src/**"}, On: &off}, nil, []string{"README.md"}, 1},
	} {
		got := audit.Check(t.Context(), audit.Input{
			Repo:     fstest.MapFS{"t.yml": {Data: []byte("x")}},
			Sources:  []audit.Source{{Tool: c.tool, Kind: audit.KindEntries, Files: []string{"t.yml"}}},
			Bindings: []audit.Binding{{Rule: "go.a.1", Tool: c.tool, Key: "a"}},
			Entries: func(string) (audit.EntriesCall, string, string) {
				return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
					return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "a", On: true, Except: []plugin.Except{c.except}}}}, nil
				}, "1.0.0", ""
			},
			SourceFiles: func(string) []string { return c.sources },
			Against: func(_ audit.Binding, e plugin.Entry) (string, string) {
				if !e.On {
					return "is off", ""
				}
				return "", ""
			},
			Tracked: audit.TrackedFiles{Known: true, Paths: c.paths},
		})
		if len(got.Findings) != c.want {
			t.Errorf("%s: findings = %v, want %d", name, got.Findings, c.want)
		}
	}
}
