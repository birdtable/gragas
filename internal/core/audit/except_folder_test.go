package audit_test

import (
	"context"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAFolderAToolIsToldToIgnoreIsOneFinding: the rules an exception turns off
// for the same paths are one finding, which names each that no waiver holds.
// Risk: a finding for every bound rule, or a waiver of one that hides the
// folder. Planted failure: one finding a rule.
func TestAFolderAToolIsToldToIgnoreIsOneFinding(t *testing.T) {
	t.Parallel()
	off := false
	ignored := []plugin.Except{{Files: []string{"gen/**"}, On: &off}}
	entry := func(key string) plugin.Entry {
		return plugin.Entry{Key: key, On: true, Except: ignored}
	}
	read := func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: []plugin.Entry{entry("a"), entry("b"), entry("c")}}, nil
	}
	check := func(waived string, soft bool, skipped string) audit.Result {
		return audit.Check(t.Context(), audit.Input{
			Repo:     fstest.MapFS{"t.yml": {Data: []byte("x")}},
			Sources:  []audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"t.yml"}}},
			Bindings: []audit.Binding{{Rule: "go.a.1", Tool: "t", Key: "a", Soft: soft}, {Rule: "go.b.1", Tool: "t", Key: "b"}, {Rule: "go.c.1", Tool: "t", Key: "c"}},
			Entries: func(string) (audit.EntriesCall, string, string) {
				return read, "1.0.0", ""
			},
			Skipped:      func(rule string) bool { return rule == skipped },
			ExemptFolder: func(rule, folder string) (string, bool) { return "2027-01-01", rule == waived && folder == "gen" },
			Against: func(_ audit.Binding, e plugin.Entry) (string, string) {
				if !e.On {
					return "is off", ""
				}
				return "", ""
			},
			Tracked: audit.TrackedFiles{Known: true, Paths: []string{"gen/x.go"}},
		})
	}
	// a rule that fails no run does not stand for one that does
	for _, c := range []struct {
		claim      string
		waived     string
		soft       bool
		rule, want string
	}{
		{"one finding names every rule", "", false, "go.a.1", "3 rules are off for gen/**: go.a.1, go.b.1, go.c.1"},
		{"a waived rule is not named", "go.a.1", false, "go.b.1", "2 rules are off for gen/**: go.b.1, go.c.1"},
		{"a rule that fails no run does not stand for one that does", "", true, "go.b.1", "3 rules are off for gen/**: go.a.1, go.b.1, go.c.1"},
	} {
		got := check(c.waived, c.soft, "").Findings
		if len(got) != 1 || got[0].Rule != c.rule || got[0].Missing != c.want {
			t.Errorf("%s: findings = %v, want one of %s: %q", c.claim, got, c.rule, c.want)
		}
	}
	// a skipped rule's own finding is left out, and hides no other rule's
	for _, c := range []struct{ claim, waived, want string }{
		{"with nothing waived both are said together", "", "2 rules are off for gen/**: go.b.1, go.c.1"},
		{"with one waived the other is said", "go.b.1", "c for gen/** is off"},
	} {
		got := check(c.waived, false, "go.a.1").Findings
		if len(got) != 1 || got[0].Missing != c.want {
			t.Errorf("go.a.1 skipped, %q waived: findings = %v, want %q", c.waived, got, c.want)
		}
	}
}

// TestAFolderLeftOutIsWaivedByThatFolder: an exception that turns a rule off
// is looked up by each folder its paths name, never by the config's name. Risk:
// a row that names no folder clears every folder a config leaves out. Planted
// failure: the lookup is by the config file.
func TestAFolderLeftOutIsWaivedByThatFolder(t *testing.T) {
	t.Parallel()
	off := false
	anyDepth := plugin.Except{Files: []string{"**/gen/**/*.js", "**/gen/**/*.ts"}}
	mixed := plugin.Except{Files: []string{"gen/**", "**/*.x"}}
	for _, c := range []struct {
		claim   string
		except  plugin.Except
		rows    map[string]string
		until   string
		waivers []string
	}{
		{"the folder's own row", plugin.Except{Files: []string{"gen/**"}}, map[string]string{"sub/gen": "2027-01-01"}, "2027-01-01", []string{"sub/gen"}},
		{"a row for the config alone", plugin.Except{Files: []string{"gen/**"}}, map[string]string{"sub/t.yml": "2027-01-01"}, "", []string{"sub/gen"}},
		{"each folder needs its row", plugin.Except{Files: []string{"a/**", "b/c/*.x"}}, map[string]string{"sub/a": "2027-02-01"}, "", []string{"sub/a", "sub/b/c"}},
		{"the first row to run out dates it", plugin.Except{Files: []string{"a/**", "b/**"}}, map[string]string{"sub/a": "2027-02-01", "sub/b": "2027-01-01"}, "2027-01-01", []string{"sub/a", "sub/b"}},
		{"a pattern names no folder", plugin.Except{Files: []string{"**/*.x"}}, map[string]string{"sub/t.yml": "2027-01-01"}, "2027-01-01", nil},
		{"a file is no folder", plugin.Except{Files: []string{"gen/x.go"}}, map[string]string{"sub/t.yml": "2027-01-01"}, "2027-01-01", nil},
		{"a folder at any depth, as a plugin says an ignored one", anyDepth, map[string]string{"sub/gen": "2027-01-01", "sub/web/gen": "2027-02-01"}, "2027-01-01", []string{"sub/gen", "sub/web/gen"}},
		{"at any depth a row for the config is not enough", anyDepth, map[string]string{"sub/t.yml": "2027-01-01"}, "", []string{"sub/gen"}},
		{"at any depth each folder reached needs its row", anyDepth, map[string]string{"sub/gen": "2027-01-01"}, "", []string{"sub/gen", "sub/web/gen"}},
		{"a folder's row does not clear a path that names none", mixed, map[string]string{"sub/gen": "2027-01-01"}, "", []string{"sub/gen"}},
		{"with the config's row beside it", mixed, map[string]string{"sub/gen": "2027-02-01", "sub/t.yml": "2027-01-01"}, "2027-01-01", []string{"sub/gen"}},
		{"an outside list names none", plugin.Except{Outside: []string{"gen/**"}}, map[string]string{"sub/t.yml": "2027-01-01"}, "2027-01-01", nil},
	} {
		x := c.except
		x.On = &off
		var asked []string
		row := func(_, at string) (string, bool) { until, ok := c.rows[at]; return until, ok }
		got := audit.Check(t.Context(), audit.Input{
			Repo:     fstest.MapFS{"sub/t.yml": {Data: []byte("x")}},
			Sources:  []audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"sub/t.yml"}}},
			Bindings: []audit.Binding{{Rule: "go.a.1", Tool: "t", Key: "a"}},
			Entries: func(string) (audit.EntriesCall, string, string) {
				return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
					return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "a", On: true, Except: []plugin.Except{x}}}}, nil
				}, "1.0.0", ""
			},
			Exempt: row,
			ExemptFolder: func(rule, folder string) (string, bool) {
				asked = append(asked, folder)
				return row(rule, folder)
			},
			Against: func(_ audit.Binding, e plugin.Entry) (string, string) {
				if !e.On {
					return "is off", ""
				}
				return "", ""
			},
			Tracked: audit.TrackedFiles{Known: true, Paths: []string{"sub/gen/x.go", "sub/a/x", "sub/b/c/y.x", "sub/b/y", "sub/z.x", "sub/gen/x.js", "sub/web/gen/y.js"}},
		})
		until := ""
		if len(got.Exempt) == 1 {
			until = got.Exempt[0].Until
		}
		if until != c.until || len(got.Findings)+len(got.Exempt) != 1 || !slices.Equal(asked, c.waivers) {
			t.Errorf("%s: waived until %q, want %q; folders asked %v, want %v; findings %v", c.claim, until, c.until, asked, c.waivers, got.Findings)
		}
	}
}
