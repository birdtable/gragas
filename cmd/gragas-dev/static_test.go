package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestStaticMembersFollowTheChange: vet, lint and the generated files run for any change;
// explorer's checks for a change explorer's checks read; vuln and licences for a change to a module
// graph, a package manifest, the tools or the pnpm lock; every member for a change to what runs them, and for a diff
// that could not be read. Planted failure: an explorer/ change whose list leaves out explorer's
// checks is red here, as is a go.sum in a nested module that leaves out vuln. Risk: a red that
// only landing caught, the generated files and explorer most of all, merged from a builder's
// pull request that never ran the member.
func TestStaticMembersFollowTheChange(t *testing.T) {
	t.Parallel()
	base := []string{"vet-linux:15m", "vet-other:15m", "lint:20m", "generated-files:15m"}
	explorer := []string{"explorer-format:5m", "explorer-typecheck:10m", "explorer-lint:10m", "explorer-test:20m"}
	modules := []string{"vuln:10m", "licences:10m"}
	var all []string
	for _, m := range staticMembers() {
		all = append(all, m.task+":"+m.timeout)
	}
	for _, c := range []struct {
		name    string
		changed []string
		known   bool
		want    []string
	}{
		{"a Go change", []string{"internal/core/audit/audit.go"}, true, base},
		{"no change", nil, true, base},
		{"an explorer change", []string{"explorer/core/src/board.ts"}, true, slices.Concat(base, explorer)},
		{"a contract fixture", []string{"internal/testdata/contract-v1/run.json"}, true, slices.Concat(base, explorer)},
		{"go.mod", []string{"go.mod"}, true, slices.Concat(base, modules)},
		{"a nested go.sum", []string{"tools/go.sum"}, true, slices.Concat(base, modules)},
		{"a package manifest", []string{"explorer/packages/core/package.json"}, true, all},
		{"the pnpm lock", []string{"explorer/pnpm-lock.yaml"}, true, all},
		{"the Taskfile", []string{"Taskfile.yml"}, true, all},
		{"a workflow", []string{".github/workflows/test.yml"}, true, all},
		{"a diff not read", nil, false, all},
		{"a name that only ends like explorer", []string{"docs/explorer/x.md", "docs/go.mod.md"}, true, base},
	} {
		if got := staticPick(c.changed, c.known); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q; want %q", c.name, got, c.want)
		}
	}
}

// TestEveryStaticMemberIsALandingTask: each member is a task landing runs, with a timeout
// landing members reads, named once, and in Taskfile.yml. Planted failure: a member renamed in
// the Taskfile and not here is red. Risk: the static job running a check landing does not, or
// asking for a task that is gone.
func TestEveryStaticMemberIsALandingTask(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "Taskfile.yml"))
	if err != nil {
		t.Fatal(err)
	}
	taskfile := string(data)
	seen := map[string]bool{}
	for _, m := range staticMembers() {
		if _, ms, ok := landingMembersParse([]string{m.task + ":" + m.timeout}, io.Discard); !ok || len(ms) != 1 || seen[m.task] {
			t.Errorf("%s:%s is not a member landing members reads, or is named twice", m.task, m.timeout)
		}
		seen[m.task] = true
		if !regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(m.task) + `:$`).MatchString(taskfile) {
			t.Errorf("%s is no task of Taskfile.yml", m.task)
		}
		for _, w := range m.when {
			if strings.HasPrefix(w, "/") || w == "" {
				t.Errorf("%s: %q is no path of the tree", m.task, w)
			}
		}
	}
}
