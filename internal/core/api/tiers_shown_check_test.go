package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
)

// TestTheCheckHoldsItsCIRowsToTheNamesList: the check hands the list it holds
// to the rows on CI, and one with a list it cannot read ends before any row.
// Risk: the list is lost on the way, and each row is said raw.
func TestTheCheckHoldsItsCIRowsToTheNamesList(t *testing.T) {
	t.Parallel()
	seeded := func(list string) (projWorld, coreapi.ProjectAsk) {
		w, _ := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), nil, "go")
		w.SeedOutside("/names", list)
		a := asked()
		a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
		return w, a
	}
	files := map[string]string{
		"Taskfile.yml": taskfileWith, "package.json": "{}", ".husky/pre-push": "npm run zorbquux\nif zorbquux; then\n",
		".github/workflows/ci.yml": "on: [pull_request]\njobs:\n  ci:\n    runs-on: ubuntu-latest\n    steps:\n      - run: npm test\n",
	}
	w, a := seeded("zorbquux\n")
	_, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), nil, "go")
	l.Root = w.Seed("shown", files)
	l.Rulebook = w.book
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	rows := 0
	for _, n := range got.NotChecked {
		if !strings.Contains(n.Msg, "whether a CI job runs what the pre-push hook runs") {
			continue
		}
		rows++
		if strings.Contains(n.Msg, "zorbquux") || !strings.Contains(n.Msg, `"npm run <name>"`) {
			t.Errorf("the row says %q, want the name hidden", n.Msg)
		}
	}
	if rows != 1 {
		t.Errorf("%d rows on the pre-push hook, want one: %+v", rows, got.NotChecked)
	}

	w, a = seeded("(zorbquux\n")
	l.Root, l.Rulebook = w.Seed("shown", files), w.book
	got, err = checkIn(t, w, l, a)
	if !errors.Is(err, coreapi.ErrNotReady) || strings.Contains(err.Error(), "zorbquux") || len(got.NotChecked) != 0 {
		t.Errorf("with a list that cannot be read: %+v, %v; want not ready, no row and no name", got.NotChecked, err)
	}
}

// TestTheCheckHoldsItsHookFindingToTheNamesList: the finding on a word of the
// hook's wrapper says that word as the rows on CI say a command. Risk: the
// project's own word is quoted raw in the finding.
func TestTheCheckHoldsItsHookFindingToTheNamesList(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ word, says, not string }{
		"a word on no list":       {"--dry-run", `the word "--dry-run" of the wrapper`, "not shown"},
		"a listed name":           {"--zorbquux", `the word "--<name>" of the wrapper`, "zorbquux"},
		"a listed name past 60":   {"--" + strings.Repeat("a-", 26) + "zorbquux", `a-<name>" of the wrapper`, "zor"},
		"an option with a login":  {"--token=zq1x", "a word of the wrapper (not shown: it may hold a login)", "zq1x"},
		"a value that is a login": {"--url=https://bob:zq1x@$HOST", "a word of the wrapper (not shown: it may hold a login)", "zq1x"},
	} {
		book := goRules(rule("go.errors.1", "active", "task", "lint"))
		w, l := projectOf(t, book, nil, "go", "gates")
		followGates(w, book)
		w.SeedOutside("/names", "zorbquux\n")
		l.Root = w.Seed("shown", map[string]string{
			"Taskfile.yml": taskfileWith, "go.mod": "module x\n", "hooks/pre-push": "#!sh\nexec hatch hook pre-push " + c.word + " -- task pre-push\n",
		})
		l.Rulebook = w.book
		a := asked()
		a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, f := range got.Findings {
			if !strings.Contains(f.Msg, "of the wrapper") {
				continue
			}
			found++
			if !strings.Contains(f.Msg, c.says) || strings.Contains(f.Msg, c.not) {
				t.Errorf("%s: the finding says %q, want %q and no %q", name, f.Msg, c.says, c.not)
			}
		}
		if found != 1 {
			t.Errorf("%s: %d findings on the wrapper's word, want one: %+v", name, found, got.Findings)
		}
	}
}
