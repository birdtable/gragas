package audit_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// rowsOver is the rows of a check of one rule over the rule folder files of
// sgconfig.yml, one line each.
func rowsOver(t *testing.T, files fstest.MapFS) string {
	t.Helper()
	files["sgconfig.yml"] = &fstest.MapFile{Data: []byte("ruleDirs: [rules]\n")}
	got := audit.Check(t.Context(), audit.Input{
		Repo: files,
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
	var whys []string
	for _, n := range got.NotChecked {
		whys = append(whys, n.Why)
	}
	return strings.Join(whys, "\n")
}

// TestRuleFilesAreReadUpToTheirCaps: a config's rule files are read to the
// count of files, the count of folders and the size of one file, and one past
// each is said by name.
// Risk: a rule file past a cap reads as if it had been judged.
// boundary: maxRuleFiles
// boundary: maxRuleFolders
// boundary: maxRuleBytes
func TestRuleFilesAreReadUpToTheirCaps(t *testing.T) {
	t.Parallel()
	many := func(n int, name string) fstest.MapFS {
		files := fstest.MapFS{}
		for i := range n {
			files[fmt.Sprintf(name, i)] = &fstest.MapFile{Data: []byte("x")}
		}
		return files
	}
	sized := func(n int) fstest.MapFS {
		return fstest.MapFS{"rules/a.yml": {Data: slices.Repeat([]byte("a"), n)}}
	}
	// The named folder is looked up (1) and walked (1), so a folder below it
	// is the third.
	for name, c := range map[string]struct {
		files fstest.MapFS
		says  string
		past  bool
	}{
		"500 rule files":  {many(500, "rules/r%d.yml"), "more than 500 rule files", false},
		"501 rule files":  {many(501, "rules/r%d.yml"), "more than 500 rule files", true},
		"2000 folders":    {many(1998, "rules/d%d/x.txt"), "more than 2000 folders", false},
		"2001 folders":    {many(1999, "rules/d%d/x.txt"), "more than 2000 folders", true},
		"a file of 1 MiB": {sized(1 << 20), "larger than 1 MiB", false},
		"one byte more":   {sized(1<<20 + 1), "larger than 1 MiB", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := rowsOver(t, c.files); strings.Contains(got, c.says) != c.past {
				t.Errorf("rows %q; want %q said: %t", got, c.says, c.past)
			}
		})
	}
}
