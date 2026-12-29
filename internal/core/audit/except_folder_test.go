package audit_test

import (
	"context"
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
	check := func(waived string, soft bool) audit.Result {
		return audit.Check(t.Context(), audit.Input{
			Repo:     fstest.MapFS{"t.yml": {Data: []byte("x")}},
			Sources:  []audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"t.yml"}}},
			Bindings: []audit.Binding{{Rule: "go.a.1", Tool: "t", Key: "a", Soft: soft}, {Rule: "go.b.1", Tool: "t", Key: "b"}, {Rule: "go.c.1", Tool: "t", Key: "c"}},
			Entries: func(string) (audit.EntriesCall, string, string) {
				return read, "1.0.0", ""
			},
			Exempt: func(rule, _ string) (string, bool) { return "2027-01-01", rule == waived },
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
		got := check(c.waived, c.soft).Findings
		if len(got) != 1 || got[0].Rule != c.rule || got[0].Missing != c.want {
			t.Errorf("%s: findings = %v, want one of %s: %q", c.claim, got, c.rule, c.want)
		}
	}
}
