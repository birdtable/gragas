package journeys

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	testenv "github.com/birdtable/go-testkit"
)

// reviewTime is the time of day a line of the history holds, after its masked
// day.
var reviewTime = regexp.MustCompile(`<day>T\d{2}:\d{2}:\d{2}Z`)

// reviewShown is a review as its golden holds it: a release's screen with the
// time of the line masked too.
func reviewShown(args []string, r result, dir string) string {
	return reviewTime.ReplaceAllString(releaseShown(args, r, dir), "<time>")
}

// TestAReviewOfACheckersBuiltFilesIsPlannedThenRecordedAsOneLine: release
// review shows the line it would write and writes nothing, and with --apply adds
// that one line to history.jsonl. Both screens are held whole by a golden, with both folders of
// built files named. Risk: an owner who puts their name to files the screen
// does not name.
func TestAReviewOfACheckersBuiltFilesIsPlannedThenRecordedAsOneLine(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	book := filepath.Join(dir, "book")
	put(t, book, withOwnerCheckers(releasable(t)))
	committedBook(t, book)
	put(t, filepath.Join(dir, "owner"), map[string]string{
		"checkers/sample/main.wasm": "a checker's compiled output\n",
		"checkers/" + ownBuilt:      "a checker's compiled output\n",
		"analyzers/analyzers.wasm":  "the Go analyzers' compiled output\n",
	})
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	before := read(t, book, "history.jsonl")
	plan := []string{"release", "review", "sample", "--reviewer", "sam",
		"--checkers", filepath.Join(dir, "owner", "checkers"),
		"--go-analyzers", filepath.Join(dir, "owner", "analyzers")}

	r := run(t, book, env, plan...)
	uitest.Golden(t, "release-review-plan-80", reviewShown(plan, r, dir))
	if r.code != 6 || read(t, book, "history.jsonl") != before {
		t.Errorf("the plan alone: exit %d, want declined with nothing written\n%s%s", r.code, r.stdout, r.stderr)
	}

	apply := slices.Concat(plan, []string{"--apply"})
	r = run(t, book, env, apply...)
	uitest.Golden(t, "release-review-apply-80", reviewShown(apply, r, dir))
	added, kept := strings.CutPrefix(read(t, book, "history.jsonl"), before)
	if r.code != 0 || !kept || strings.Count(added, "\n") != 1 || !strings.Contains(added, `"entity":"checker:sample"`) {
		t.Errorf("release review --apply: exit %d and the history gained %q, want done and one line of the checker\n%s%s", r.code, added, r.stdout, r.stderr)
	}
}
