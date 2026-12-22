package coreapi_test

import (
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckNoticesAHistoryGitDoesNotMergeByUnion (A38): a book whose folder's
// .gitattributes does not give history.jsonl the union merge is a notice that
// names the line and the file, and the word stays done; the line anchored or
// not, after lines of the folder's own, is no notice.
func TestCheckNoticesAHistoryGitDoesNotMergeByUnion(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, attrs string
		notice      bool
	}{
		{"no attributes file", "", true},
		{"lines of its own only", "* text=auto eol=lf\n", true},
		{"the union taken back", "/history.jsonl merge=union\nhistory.jsonl -merge\n", true},
		{"the line init writes", "* text=auto eol=lf\n/history.jsonl merge=union\n", false},
		{"the line unanchored", "history.jsonl merge=union\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := checkFiles(checkRules, "")
			if c.attrs != "" {
				files = maps.Clone(files)
				files["book/.gitattributes"] = c.attrs
			}
			w := porttest.NewWorld(t)
			seedPlanned(w)
			w.SeedSchemas(allSchemas()...)
			w.Instant(time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC))
			root := w.Seed(checkRepoRoot, files)
			w.SeedRepo(root, checkRepo(files, nil))
			out, ref := check(t, w, root, "origin/main")
			if ref != nil || out.Word() != model.Done {
				t.Fatalf("word %q, refused %v; want done", out.Word(), ref)
			}
			var got []model.Notice
			for _, n := range out.Validation.Notices {
				if n.Entity == "book/history.jsonl" {
					got = append(got, n)
				}
			}
			switch {
			case !c.notice && len(got) != 0:
				t.Fatalf("notices %+v; want none", got)
			case c.notice && (len(got) != 1 || !strings.Contains(got[0].Msg, "/history.jsonl merge=union to book/.gitattributes")):
				t.Fatalf("notices %+v; want one naming the line and book/.gitattributes", got)
			}
		})
	}
}
