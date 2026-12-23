package audit_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// hidden is a stand-in for what hides words: every text of a list is one word.
func hidden(v any) any {
	list, ok := v.([]any)
	if !ok {
		return "hidden"
	}
	out := make([]any, len(list))
	for i := range list {
		out[i] = "hidden"
	}
	return out
}

// TestARowsWordsAreSaidMaskedAndCountedAsRead: a finding writes what said
// gives for a row's words, and the counts go by the rows as read, so two words
// that are said alike are still two. Risk: a mask turns a new exclusion into
// the old one, and it goes unreported.
func TestARowsWordsAreSaidMaskedAndCountedAsRead(t *testing.T) {
	t.Parallel()
	rows := func(paths string) []audit.Counted {
		return audit.CountOf(audit.Doc{Path: ".golangci.yml", Text: "linters:\n  exclusions:\n    paths: [" + paths + "]\n"}, configs())
	}
	got := audit.CheckCounts(rules(), rows("zorbquux-a"), rows("zorbquux-a, zorbquux-b"), hidden)
	if len(got) != 1 || !strings.Contains(got[0].Missing, "hidden") || strings.Contains(got[0].Missing, "zorbquux") {
		t.Errorf("an exclusion added that is said as the old one: %+v", got)
	}
	keep := func(items string) []audit.Counted {
		return formedRows("linters:\n  exclusions:\n    paths-except: [" + items + "]\n")
	}
	got = audit.CheckCounts(rules(), keep("zorbquux-a, b"), keep("zorbquux-c"), hidden)
	if len(got) != 1 || !strings.HasSuffix(got[0].Missing, "linters.exclusions.paths-except: [\"hidden\"]") {
		t.Errorf("a kept list changed: %+v", got)
	}
}
