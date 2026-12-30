package audit_test

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAConfigThatIsNotThereIsOneFinding: a tool with no config gets one
// finding, which says the names looked for, where, and the key of each rule.
// Risk: a finding a rule, none of which says what to add. Planted failure: the
// findings left one a rule.
func TestAConfigThatIsNotThereIsOneFinding(t *testing.T) {
	t.Parallel()
	read := func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{}, nil
	}
	hide := func(s string) string { return strings.ReplaceAll(s, "hidden", "***") }
	check := func(dir string, soft bool, bindings ...audit.Binding) []audit.Finding {
		bindings[0].Soft = soft
		return audit.Check(t.Context(), audit.Input{
			Repo:     fstest.MapFS{},
			Dir:      dir,
			Shown:    hide,
			Sources:  []audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"t.yml", "t.yaml"}}},
			Bindings: bindings,
			Entries: func(string) (audit.EntriesCall, string, string) {
				return read, "1.0.0", ""
			},
		}).Findings
	}
	a, b := audit.Binding{Rule: "go.a.1", Tool: "t", Key: "a"}, audit.Binding{Rule: "go.b.1", Tool: "t", Key: "b"}
	for _, c := range []struct {
		name       string
		dir        string
		soft       bool
		bindings   []audit.Binding
		rule, want string
	}{
		{"at the root one finding names each rule and its key", "", false, []audit.Binding{a, b}, "go.a.1", "there is no t.yml: check looks for t.yml or t.yaml at the root of the repository, so 2 rules are not held: go.a.1 (a), go.b.1 (b)"},
		{"in a folder a rule that fails no run does not stand for one that does", "svc", true, []audit.Binding{a, b}, "go.b.1", "there is no t.yml: check looks for t.yml or t.yaml in svc, so 2 rules are not held: go.a.1 (a), go.b.1 (b)"},
		{"the folder is said as it may be shown", "a/hidden", false, []audit.Binding{a}, "go.a.1", "there is no t.yml: check looks for t.yml or t.yaml in a/***, so 1 rule is not held: go.a.1 (a)"},
		{"one rule is said in the singular", "", false, []audit.Binding{a}, "go.a.1", "there is no t.yml: check looks for t.yml or t.yaml at the root of the repository, so 1 rule is not held: go.a.1 (a)"},
	} {
		got := check(c.dir, c.soft, c.bindings...)
		if len(got) != 1 || got[0].Rule != c.rule || got[0].Missing != c.want || !got[0].Absent() {
			t.Errorf("%s: in %q, soft %v: findings = %v, want one of %s: %q", c.name, c.dir, c.soft, got, c.rule, c.want)
		}
	}
}

// TestOnlyWhatSaysTheFileIsNotThereIsFolded: a tool's defaults can give a
// finding on the file that says something else, such as that a key is off.
// Risk: it reads "not held" and its reason is lost. Planted: every finding on
// the file folded.
func TestOnlyWhatSaysTheFileIsNotThereIsFolded(t *testing.T) {
	t.Parallel()
	of := func(rule, missing string) audit.Finding {
		return audit.Finding{Rule: rule, Tool: "t", Key: "k", File: "t.yml", Missing: missing}
	}
	off := of("go.a.2", "k is off")
	got := audit.FoldAbsent([]audit.Finding{of("go.a.1", "there is no t.yml, so k is not set"), off},
		0, "t.yml", []string{"t.yml"}, "at the root of the repository", func(audit.Finding) bool { return false })
	if len(got) != 2 || got[0].Key != "" || got[1] != off {
		t.Errorf("findings = %+v", got)
	}
}

// TestARuleSkippedForTheProjectIsInNoFold: the one finding of a config that is
// not there names the rules still held to, and carries the id of one of them.
// Risk: it names a skipped rule, or goes with it and takes the others along.
// Planted failure: the fold made first.
func TestARuleSkippedForTheProjectIsInNoFold(t *testing.T) {
	t.Parallel()
	got := audit.Check(t.Context(), audit.Input{
		Repo:     fstest.MapFS{},
		Sources:  []audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"t.yml"}}},
		Bindings: []audit.Binding{{Rule: "go.a.1", Tool: "t", Key: "a"}, {Rule: "go.b.1", Tool: "t", Key: "b"}},
		Skipped:  func(rule string) bool { return rule == "go.a.1" },
		Entries: func(string) (audit.EntriesCall, string, string) {
			return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{}, nil
			}, "1.0.0", ""
		},
	}).Findings
	const want = "there is no t.yml: check looks for t.yml at the root of the repository, so 1 rule is not held: go.b.1 (b)"
	if len(got) != 1 || got[0].Rule != "go.b.1" || got[0].Missing != want {
		t.Errorf("findings = %v, want one of go.b.1: %q", got, want)
	}
}
