package format

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// lockedBook checks a book of the two rules go.errors.1 and go.layout.1, with
// lock as its ids.lock ("" for none).
func lockedBook(t *testing.T, lock string) []Finding {
	t.Helper()
	files := map[string]string{}
	if lock != "" {
		files[LockFile] = lock
	}
	p, root := seeded(t, files)
	l := Loaded{Book: model.Book{Rules: []model.Rule{{ID: "go.errors.1"}, {ID: "go.layout.1"}}}}
	if err := CheckTables(p.Tree, root, &l, map[string]Site{}); err != nil {
		t.Fatal(err)
	}
	return l.Findings
}

func TestALockedIDHeldByARuleLoadsClean(t *testing.T) {
	t.Parallel()
	if got := lockedBook(t, "# every id ever issued\ngo.errors.1\ngo.layout.1\n"); len(got) != 0 {
		t.Fatalf("findings = %v; want none", got)
	}
}

func TestALockedIDNoRuleHoldsIsAFindingAtItsLine(t *testing.T) {
	t.Parallel()
	got := lockedBook(t, "# every id ever issued\ngo.errors.1\ngo.errors.3\n\ngo.layout.1\n")
	if len(got) != 1 {
		t.Fatalf("findings = %v; want the one for go.errors.3", got)
	}
	f := got[0]
	if f.File != LockFile || f.Line != 3 || !strings.HasPrefix(f.Msg, "go.errors.3 was issued and is gone") || strings.Contains(f.Msg, "alias") {
		t.Errorf("finding = %+v; want %s:3 naming go.errors.3 and advising no alias", f, LockFile)
	}
}

func TestABookWithNoLockHoldsNoLockFinding(t *testing.T) {
	t.Parallel()
	if got := lockedBook(t, ""); len(got) != 0 {
		t.Fatalf("findings = %v; want none", got)
	}
}
