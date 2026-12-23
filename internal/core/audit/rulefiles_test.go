package audit_test

import (
	"bytes"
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

// TestARuleFileReadPastItsTimeSaysItsSize: a rule file whose read ran out of
// time says how large it is, and another limit says no size.
//
// Risk: a person cannot tell a huge file from a slow machine. Planted: the
// message with no size, and a size beside every limit.
func TestARuleFileReadPastItsTimeSaysItsSize(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		size  int
		limit plugin.Limit
		says  string
	}{
		"a few bytes":   {12, plugin.LimitTime, " (the file is 12 bytes)"},
		"over a KiB":    {1025, plugin.LimitTime, " (the file is 2 KiB)"},
		"a whole MiB":   {1 << 20, plugin.LimitTime, " (the file is 1.0 MiB)"},
		"another limit": {12, plugin.LimitResponse, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			limit := &plugin.LimitError{What: c.limit}
			got := audit.Check(t.Context(), audit.Input{
				Repo: fstest.MapFS{
					"sgconfig.yml": {Data: []byte("ruleDirs: [rules]\n")},
					"rules/a.yml":  {Data: bytes.Repeat([]byte("#"), c.size)},
				},
				Sources: []audit.Source{{
					Tool: "standin", Files: []string{"sgconfig.yml"}, Kind: audit.KindEntries,
					RuleFiles: &model.RuleFiles{Dirs: "ruleDirs", Ext: []string{".yml"}, As: "rules.yml"},
				}},
				Bindings: []audit.Binding{{Rule: "s.lint.1", Tool: "standin", Key: "no-eval"}},
				Weigh:    func(audit.Binding, plugin.Entry) (string, []string) { return "", nil },
				Entries: func(string) (audit.EntriesCall, string, string) {
					return func(_ context.Context, r plugin.PlanRequest) (plugin.EntriesResponse, error) {
						if *r.Config[0].Data.Text == "" { // the probe over no rule
							return plugin.EntriesResponse{Entries: []plugin.Entry{}}, nil
						}
						return plugin.EntriesResponse{}, limit
					}, "1.0.0", ""
				},
			})
			want := "rules/a.yml was not read: " + limit.Error() + c.says
			if !slices.ContainsFunc(got.NotChecked, func(n audit.NotChecked) bool { return n.Why == want }) {
				t.Errorf("not checked = %+v, want a row %q", got.NotChecked, want)
			}
		})
	}
}
