package link

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestNothingThatJudgesReadsTheProposedViews: the views of proposed rules are
// named by their own three, the list a query is offered and the shipped query,
// and by nothing else gragas runs.
// Risk: check, prove, a preset or a release holds a rule that is only proposed.
func TestNothingThatJudgesReadsTheProposedViews(t *testing.T) {
	t.Parallel()
	named := []string{"proposed_rule_packages", "proposed_file_rules", "proposed_package_rules", `"proposed_"`}
	for _, d := range AppliesDefinitions() {
		if !strings.HasPrefix(d.Name, "proposed_") && strings.Contains(d.Query, "proposed_") {
			t.Errorf("the view %s reads a view of proposed rules", d.Name)
		}
	}
	got := []string{}
	for _, dir := range []string{"internal", "cmd"} {
		tree := os.DirFS("../../../" + dir)
		err := fs.WalkDir(tree, ".", func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(p, "_test.go") || strings.Contains(p, "testdata/") {
				return err
			}
			data, err := fs.ReadFile(tree, p)
			if slices.ContainsFunc(named, func(n string) bool { return strings.Contains(string(data), n) }) {
				got = append(got, dir+"/"+p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(got)
	want := []string{"internal/core/link/views_applies.go", "internal/core/link/views_offered.go", "internal/host/assets/queries/saved_queries.jsonl"}
	if !slices.Equal(got, want) {
		t.Errorf("the views of proposed rules are named in %q, want %q alone", got, want)
	}
}
