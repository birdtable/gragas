package audit_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestARowSaysThatTheToolsPackagesAreNotInstalled: a read that finds no
// packages for the tool to load marks its row so, for a tool with one config
// and for one with rule files, and the row of the next tool, whose config is
// refused before its plugin is asked, is not marked.
// Risk: the packages of one tool are said to be missing for another, or for
// none.
func TestARowSaysThatTheToolsPackagesAreNotInstalled(t *testing.T) {
	t.Parallel()
	missing := fmt.Errorf("the scratch folder could not be made: %w", port.ErrNoPackages)
	got := audit.Check(t.Context(), audit.Input{
		Repo: fstest.MapFS{"one.json": {Data: []byte("{}")}, "files.yml": {Data: []byte("ruleDirs: [rules]\n")}, "other.json": {Data: []byte("\xff")}},
		Sources: []audit.Source{
			{Tool: "one", Files: []string{"one.json"}, Kind: audit.KindEntries},
			{Tool: "files", Files: []string{"files.yml"}, Kind: audit.KindEntries,
				RuleFiles: &model.RuleFiles{Dirs: "ruleDirs", Ext: []string{".yml"}, As: "rules.yml"}},
			{Tool: "other", Files: []string{"other.json"}, Kind: audit.KindEntries},
		},
		Bindings: []audit.Binding{{Rule: "s.lint.1", Tool: "one", Key: "a"}, {Rule: "s.lint.2", Tool: "files", Key: "a"}, {Rule: "s.lint.3", Tool: "other", Key: "a"}},
		Weigh:    func(audit.Binding, plugin.Entry) (string, []string) { return "", nil },
		Entries: func(string) (audit.EntriesCall, string, string) {
			return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{}, missing
			}, "1.0.0", ""
		},
	})
	marked := map[string]bool{}
	for _, n := range got.NotChecked {
		marked[n.Tool] = n.Uninstalled
	}
	if len(marked) != 3 || !marked["one"] || !marked["files"] || marked["other"] {
		t.Errorf("marked %v, rows %+v", marked, got.NotChecked)
	}
}

// TestRuleFilesReadAloneSayTheToolsPackagesAreNotInstalled: the caller that
// reads a tool's rule files by themselves is told so too.
// Planted failure: ReadRules gives the reason alone.
func TestRuleFilesReadAloneSayTheToolsPackagesAreNotInstalled(t *testing.T) {
	t.Parallel()
	for _, err := range []error{port.ErrNoPackages, port.ErrNotCompiled} {
		entries := func(string) (audit.EntriesCall, string, string) {
			return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{}, fmt.Errorf("not read: %w", err)
			}, "1.0.0", ""
		}
		got, why, halt := audit.ReadRules(t.Context(), fstest.MapFS{"rules/a.yml": {Data: []byte("id: a\n")}}, entries, audit.RuleConfig{
			Tool: "files", File: "files.yml", Data: []byte("ruleDirs: [rules]\n"),
			Rules: model.RuleFiles{Dirs: "ruleDirs", Ext: []string{".yml"}, As: "rules.yml"}})
		if halt != nil || why == "" || got.Uninstalled != errors.Is(err, port.ErrNoPackages) {
			t.Errorf("%v: %+v, %q, %v", err, got, why, halt)
		}
	}
}
