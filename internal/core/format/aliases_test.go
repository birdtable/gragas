package format

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// oldIDs checks a book of go.errors.2, whose old ids are old, beside
// go.layout.1, with lock as its ids.lock ("" for none). It gives what each
// finding says.
func oldIDs(t *testing.T, lock string, old []model.RuleID) []string {
	t.Helper()
	files := map[string]string{}
	if lock != "" {
		files[LockFile] = lock
	}
	p, root := seeded(t, files)
	rules := []model.Rule{
		{ID: "go.errors.2", Aliases: old},
		{ID: "go.layout.1", Status: model.Retired},
	}
	l := Loaded{Book: model.Book{Rules: rules}}
	if err := CheckTables(p.Tree, root, &l, map[string]Site{}); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range l.Findings {
		got = append(got, f.Msg)
	}
	return got
}

// TestAnOldIDThatIsInUseOrNeverIssuedIsRefused: an old id that is a rule's id, and
// one ids.lock lacks, is one finding, by name.
func TestAnOldIDThatIsInUseOrNeverIssuedIsRefused(t *testing.T) {
	t.Parallel()
	const locked = "go.errors.2\ngo.layout.1\n"
	for _, c := range []struct {
		name, lock string
		old        []model.RuleID
		want       string
	}{
		{"the id of a rule, a retired one", "", []model.RuleID{"go.layout.1"},
			"go.layout.1 is an old id of go.errors.2 and the id of a rule: an id is used once, so take it out of aliases"},
		{"not in ids.lock", locked, []model.RuleID{"go.errors.1"},
			"go.errors.1, an old id of go.errors.2, is not in ids.lock: an old id is one that was issued, so it stands there on a line of its own"},
	} {
		if got := oldIDs(t, c.lock, c.old); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: findings %q, want %q", c.name, got, c.want)
		}
	}
}

// TestAnOldIDOfAPartNoRuleIsInIsTaken: a whole part is renamed, so the first
// word of an old id is free.
func TestAnOldIDOfAPartNoRuleIsInIsTaken(t *testing.T) {
	t.Parallel()
	if got := oldIDs(t, "", []model.RuleID{"golang.errors.1"}); len(got) != 0 {
		t.Fatalf("findings %q, want none", got)
	}
}

// TestALockedIDHeldAsAnOldIDIsNotGone: a renumbered rule holds the id ids.lock
// lists for it.
func TestALockedIDHeldAsAnOldIDIsNotGone(t *testing.T) {
	t.Parallel()
	got := oldIDs(t, "go.errors.1\ngo.errors.2\ngo.layout.1\n", []model.RuleID{"go.errors.1"})
	if len(got) != 0 {
		t.Fatalf("findings %q, want none", got)
	}
}
