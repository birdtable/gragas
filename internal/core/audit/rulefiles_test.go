package audit_test

import (
	"context"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestARuleFolderThatIsALinkIsNotRead: the tool follows a linked folder and
// check reads none, so it says so by name.
// Risk: a rule reads as held, or as missing, from a folder nothing looked in.
func TestARuleFolderThatIsALinkIsNotRead(t *testing.T) {
	t.Parallel()
	got := audit.Check(t.Context(), audit.Input{
		Repo: fstest.MapFS{
			"sgconfig.yml": {Data: []byte("ruleDirs: [rules]\n")},
			"deep/a.yml":   {Data: []byte("id: no-eval\n")},
			"rules":        {Data: []byte("deep"), Mode: fs.ModeSymlink},
		},
		Sources: []audit.Source{{
			Tool: "standin", Files: []string{"sgconfig.yml"}, Kind: audit.KindEntries,
			RuleFiles: &model.RuleFiles{Dirs: "ruleDirs", Ext: []string{".yml"}, As: "rules.yml"},
		}},
		Bindings: []audit.Binding{{Rule: "s.lint.1", Tool: "standin", Key: "no-eval"}},
		Weigh:    func(audit.Binding, plugin.Entry) (string, []string) { return "", nil },
		Entries: func(string) (audit.EntriesCall, string, string) {
			return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{}}, nil
			}, "1.0.0", ""
		},
	})
	want := "the folder rules was not read: rules is a link"
	if !slices.ContainsFunc(got.NotChecked, func(n audit.NotChecked) bool { return n.Why == want }) {
		t.Fatalf("not checked = %+v, want a row %q", got.NotChecked, want)
	}
}
