package audit_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// linkedRules is a check of a rule folder pkg/rules, which follow leads to store/rules.
func linkedRules(t *testing.T, follow func(string) (string, error)) []string {
	t.Helper()
	got := audit.Check(t.Context(), audit.Input{
		Follow: follow,
		Repo: fstest.MapFS{
			"sgconfig.yml":      {Data: []byte("ruleDirs: [pkg/rules]\n")},
			"store/rules/a.yml": {Data: []byte("id: a\n")},
			"store/rules/b.yml": {Data: []byte("a.yml"), Mode: fs.ModeSymlink},
		},
		Sources: []audit.Source{{
			Tool: "standin", Files: []string{"sgconfig.yml"}, Kind: audit.KindEntries,
			RuleFiles: &model.RuleFiles{Dirs: "ruleDirs", Ext: []string{".yml"}, As: "rules.yml"},
		}},
		Bindings: []audit.Binding{{Rule: "s.lint.1", Tool: "standin", Key: "a"}},
		Weigh:    func(audit.Binding, plugin.Entry) (string, []string) { return "", nil },
		Entries: func(string) (audit.EntriesCall, string, string) {
			return func(_ context.Context, r plugin.PlanRequest) (plugin.EntriesResponse, error) {
				out := plugin.EntriesResponse{Entries: []plugin.Entry{}}
				if strings.Contains(*r.Config[0].Data.Text, "id: a") {
					out.Entries = []plugin.Entry{{Key: "a"}}
				}
				return out, nil
			}, "1.0.0", ""
		},
	})
	var said []string
	for _, n := range got.NotChecked {
		said = append(said, n.Why)
	}
	for _, f := range got.Findings {
		said = append(said, "finding: "+f.Missing)
	}
	return said
}

// TestARuleFolderBehindALinkIsReadWhereItLeads: a link on the way to a rule folder is followed, a link inside the folder
// is unread and said, and a link that cannot be followed leaves the folder unread.
//
// Risk: a package a package manager links reads as no rule at all. Planted: the link refused, and the link inside passed
// over without a word.
func TestARuleFolderBehindALinkIsReadWhereItLeads(t *testing.T) {
	t.Parallel()
	followed := linkedRules(t, func(string) (string, error) { return "store/rules", nil })
	if len(followed) != 1 || followed[0] != "store/rules/b.yml was not read: it is a link" {
		t.Errorf("followed: %q, want the link inside the folder alone", followed)
	}
	out := linkedRules(t, func(string) (string, error) { return "", errors.New("it leads out") })
	if !slices.ContainsFunc(out, func(s string) bool {
		return strings.HasSuffix(s, "cannot be followed inside the project: it leads out")
	}) {
		t.Errorf("out of the project: %q", out)
	}
}
