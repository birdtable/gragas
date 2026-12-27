package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// reviewBook is a rulebook that asks for a second reviewer, with the owners me,
// who publishes the check no-loops, and ann. It answers its folder, the folder of
// the built check, and what runs gragas in it.
func reviewBook(t *testing.T) (dir, built string, run func(...string) (int, string)) {
	t.Helper()
	return reviewBookOver(t, lockConfig(t), "no-loops")
}

// reviewBookOver is reviewBook over cfg, with a row for each of names.
func reviewBookOver(t *testing.T, cfg config.Config, names ...string) (dir, built string, run func(...string) (int, string)) {
	t.Helper()
	dir, run = lineBookOver(t, cfg)
	rows := ""
	for _, name := range names {
		rows += `{"name":"` + name + `","tool":"lint","publisher":"me","licence":"MIT","tests":"testdata"}` + "\n"
	}
	writeIn(t, dir, "checkers.jsonl", rows)
	checkedBy(t, dir, names...)
	edit(t, dir, "rulebook.json", `"owners": [`, `"owners": [
    {
      "checker_publishers": false,
      "owner_id": "ann"
    },`)
	edit(t, dir, "rulebook.json", `"checker_second_reviewer": false`, `"checker_second_reviewer": true`)
	built = t.TempDir()
	if err := os.Mkdir(filepath.Join(built, "no-loops"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeIn(t, built, "no-loops/index.js", noLoopsCode)
	return dir, built, run
}

// released runs gragas release --apply and says whether it wrote a folder.
func released(t *testing.T, built string, run func(...string) (int, string)) (bool, string) {
	t.Helper()
	out := t.TempDir()
	code, said := run("release", "--releases", out, "--checkers", built, "--apply")
	folders, err := os.ReadDir(out)
	if err != nil {
		t.Fatal(err)
	}
	if (code == 0) != (len(folders) == 1) {
		t.Fatalf("gragas release: exit %d and %d folders\n%s", code, len(folders), said)
	}
	return code == 0, said
}

// TestAReleaseWithARecordedReviewPasses: the line release review writes is the
// one release counts, and it holds the reviewer, the digest and no folder of
// this machine.
// Risk: a command whose review no release counts.
func TestAReleaseWithARecordedReviewPasses(t *testing.T) {
	t.Parallel()
	dir, built, run := reviewBook(t)
	if code, said := run("release", "review", "no-loops", "--checkers", built, "--reviewer", "ann", "--apply"); code != 0 {
		t.Fatalf("gragas release review: exit %d\n%s", code, said)
	}
	lines := strings.Split(strings.TrimSpace(readIn(t, dir, "history.jsonl")), "\n")
	line := lines[len(lines)-1]
	for _, want := range []string{`"kind":"checker-review"`, `"entity":"checker:no-loops"`, `"who":"ann"`, `"reviewed":"` + noLoopsDigest + `"`} {
		if !strings.Contains(line, want) {
			t.Errorf("the line lacks %s:\n%s", want, line)
		}
	}
	if strings.Contains(line, built) || strings.Contains(line, `"after"`) {
		t.Errorf("the line holds a folder of this machine, or an after:\n%s", line)
	}
	if ok, said := released(t, built, run); !ok {
		t.Errorf("a reviewed checker was not released\n%s", said)
	}
	if code, said := run("release", "review", "no-loops", "--checkers", built, "--reviewer", "ann", "--apply"); code == 0 || !strings.Contains(said, "recorded already") {
		t.Errorf("the same review twice: exit %d\n%s", code, said)
	}
}

// TestAReleaseWithNoReviewIsRefused: the refusal names the review and the
// command that records one, and not the setting.
// Risk: an owner told to switch the review off.
func TestAReleaseWithNoReviewIsRefused(t *testing.T) {
	t.Parallel()
	_, built, run := reviewBook(t)
	ok, said := released(t, built, run)
	flat := strings.Join(strings.Fields(said), " ")
	if ok || !strings.Contains(flat, "no review is recorded") || !strings.Contains(flat, "gragas release review no-loops") || strings.Contains(flat, "checker_second_reviewer") {
		t.Errorf("released %v, want it refused naming the review and its command\n%s", ok, said)
	}
}

// TestAReviewThatWouldNotCountIsNotRecorded: the publisher and a person
// who is no owner are refused with nothing written.
// Risk: a line that reads as a review and is none.
func TestAReviewThatWouldNotCountIsNotRecorded(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ reviewer, says string }{
		"the publisher": {"me", "its publisher's own"},
		"no owner":      {"bo", "by no owner of the rulebook"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			refusedReview(t, "a", c.reviewer, c.says)
		})
	}
}

// TestAReviewWhereGitIsSetToThePublisherIsRefused: an owner's review is refused,
// with nothing written, where git is set to the publisher's id in any case of
// letters. Risk: a publisher gives another owner's name by a slip.
func TestAReviewWhereGitIsSetToThePublisherIsRefused(t *testing.T) {
	t.Parallel()
	refusedReview(t, "ME", "ann", "git is set here to the publisher's id me")
}

// refusedReview runs the review by reviewer where git's name is gitName, and holds
// that it's refused saying says and writes nothing.
func refusedReview(t *testing.T, gitName, reviewer, says string) {
	t.Helper()
	dir, built, run := reviewBook(t)
	configtest.MustGit(t, dir, nil, "config", "user.name", gitName)
	before := readIn(t, dir, "history.jsonl")
	code, said := run("release", "review", "no-loops", "--checkers", built, "--reviewer", reviewer, "--apply")
	if flat := strings.Join(strings.Fields(said), " "); code == 0 || !strings.Contains(flat, says) {
		t.Errorf("exit %d, want it refused saying %q\n%s", code, says, said)
	}
	if readIn(t, dir, "history.jsonl") != before {
		t.Error("a refused review was written")
	}
}

// TestAReviewWrittenByHandIsHeldToo: a line by the publisher or by no owner,
// put in the history without the command, releases nothing.
// Risk: a guard that stands in the command alone.
func TestAReviewWrittenByHandIsHeldToo(t *testing.T) {
	t.Parallel()
	for who, says := range map[string]string{"me": "its publisher's own", "bo": "by no owner of the rulebook"} {
		t.Run(who, func(t *testing.T) {
			t.Parallel()
			dir, built, run := reviewBook(t)
			if code, said := run("release", "review", "no-loops", "--checkers", built, "--reviewer", "ann", "--apply"); code != 0 {
				t.Fatalf("gragas release review: exit %d\n%s", code, said)
			}
			edit(t, dir, "history.jsonl", `"who":"ann"`, `"who":"`+who+`"`)
			ok, said := released(t, built, run)
			if flat := strings.Join(strings.Fields(said), " "); ok || !strings.Contains(flat, says) {
				t.Errorf("released %v, want it refused saying %q\n%s", ok, says, said)
			}
		})
	}
}

// TestAReviewCountsForItsBytesAlone: one byte changed after the review, and the
// release is refused.
// Risk: a review that covers files nobody read.
func TestAReviewCountsForItsBytesAlone(t *testing.T) {
	t.Parallel()
	_, built, run := reviewBook(t)
	if code, said := run("release", "review", "no-loops", "--checkers", built, "--reviewer", "ann", "--apply"); code != 0 {
		t.Fatalf("gragas release review: exit %d\n%s", code, said)
	}
	writeIn(t, built, "no-loops/index.js", strings.Replace(noLoopsCode, "[", "(", 1))
	if ok, said := released(t, built, run); ok || !strings.Contains(said, "no review") {
		t.Errorf("released %v after a change, want it refused for want of a review\n%s", ok, said)
	}
}

// TestAReviewWithoutApplyWritesNothing: the plan shows the line, both names and
// what it can't prove, and leaves the history as it was.
// Risk: a statement read as a proof.
func TestAReviewWithoutApplyWritesNothing(t *testing.T) {
	t.Parallel()
	dir, built, run := reviewBook(t)
	before := readIn(t, dir, "history.jsonl")
	_, said := run("release", "review", "no-loops", "--checkers", built, "--reviewer", "ann")
	flat := strings.Join(strings.Fields(said), " ")
	for _, want := range []string{"history.jsonl adds:", noLoopsDigest, "checker: no-loops, published by me", "files read: " + built, "reviewer: ann", "git is set here to: a <a@example.com>", coreapi.ReviewUnproven, "nothing was written"} {
		if !strings.Contains(flat, want) {
			t.Errorf("the plan lacks %q\n%s", want, said)
		}
	}
	if readIn(t, dir, "history.jsonl") != before {
		t.Error("a plan without --apply was written")
	}
}

// TestTheReviewKeepsNothingOfGitsIdentity: the name and address git is set to
// stand in no byte of the rulebook, of the state folder or of --json.
// Risk: a person's address published with a rulebook.
func TestTheReviewKeepsNothingOfGitsIdentity(t *testing.T) {
	t.Parallel()
	cfg := lockConfig(t)
	dir, built, run := reviewBookOver(t, cfg, "no-loops")
	configtest.MustGit(t, dir, nil, "config", "user.name", "Quillon Marsh")
	configtest.MustGit(t, dir, nil, "config", "user.email", "qmarsh@example.com")
	for _, more := range [][]string{nil, {"--apply"}} {
		code, said := run(append([]string{"release", "review", "no-loops", "--checkers", built, "--reviewer", "ann", "--json"}, more...)...)
		if more != nil && code != 0 {
			t.Fatalf("gragas release review: exit %d\n%s", code, said)
		}
		if strings.Contains(said, "Quillon") || strings.Contains(said, "qmarsh") {
			t.Errorf("--json holds git's identity\n%s", said)
		}
	}
	files := 0
	for _, root := range []string{dir, cfg.StateDir} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				if d != nil && d.Name() == ".git" {
					return filepath.SkipDir // git's own config holds it
				}
				return err
			}
			data, err := os.ReadFile(path)
			files++
			if strings.Contains(string(data), "Quillon") || strings.Contains(string(data), "qmarsh") {
				t.Errorf("%s holds git's identity", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files == 0 {
		t.Error("no file was looked at")
	}
}

// TestAReviewWithNoGitIdentitySaysSo: where git has no name the review is
// planned, and the plan says that none is shown.
// Risk: a missing name that reads as a check that passed.
func TestAReviewWithNoGitIdentitySaysSo(t *testing.T) {
	t.Parallel()
	dir, built, run := reviewBook(t)
	configtest.MustGit(t, dir, nil, "config", "--unset", "user.name")
	configtest.MustGit(t, dir, nil, "config", "--unset", "user.email")
	code, said := run("release", "review", "no-loops", "--checkers", built, "--reviewer", "ann", "--apply")
	if flat := strings.Join(strings.Fields(said), " "); code != 0 || !strings.Contains(flat, "git gives no name here, so none is shown beside the reviewer's.") {
		t.Errorf("exit %d, want the review recorded and the missing name said\n%s", code, said)
	}
}

// TestTheAnalyzersAreReviewedByTheirFolder: a rulebook with the row
// go-analyzers has each checker reviewed, that row by the folder
// --go-analyzers names, and is then released.
// Risk: a rulebook with Go analyzers that no review can release.
func TestTheAnalyzersAreReviewedByTheirFolder(t *testing.T) {
	t.Parallel()
	_, built, run := reviewBookOver(t, lockConfig(t), "go-analyzers", "no-loops")
	code, out := t.TempDir(), t.TempDir()
	writeIn(t, code, "go.mod", "module house/analyzers\n")
	folders := []string{"--checkers", built, "--go-analyzers", code}
	release := append([]string{"release", "--releases", out, "--apply"}, folders...)
	for _, name := range []string{"no-loops", "go-analyzers"} {
		if exit, said := run(release...); exit == 0 {
			t.Fatalf("released before %s was reviewed\n%s", name, said)
		}
		exit, said := run(append([]string{"release", "review", name, "--reviewer", "ann", "--apply"}, folders...)...)
		if exit != 0 {
			t.Fatalf("gragas release review %s: exit %d\n%s", name, exit, said)
		}
		if name == "go-analyzers" && !strings.Contains(said, "files read: "+code) {
			t.Errorf("the plan names another folder than the analyzers'\n%s", said)
		}
	}
	if exit, said := run(release...); exit != 0 {
		t.Errorf("gragas release: exit %d after both reviews\n%s", exit, said)
	}
}

// TestTheReviewsPlanCoversTheBytesRead: two reviews of one checker by one owner,
// of files one byte apart, have a plan digest each.
// Risk: a history line whose yes could have been given to other files.
func TestTheReviewsPlanCoversTheBytesRead(t *testing.T) {
	t.Parallel()
	dir, built, run := reviewBook(t)
	var plans []string
	for _, code := range []string{noLoopsCode, strings.Replace(noLoopsCode, "[", "(", 1)} {
		writeIn(t, built, "no-loops/index.js", code)
		if code, said := run("release", "review", "no-loops", "--checkers", built, "--reviewer", "ann", "--apply"); code != 0 {
			t.Fatalf("gragas release review: exit %d\n%s", code, said)
		}
		lines := strings.Split(strings.TrimSpace(readIn(t, dir, "history.jsonl")), "\n")
		var entry struct{ Kind, Plan string }
		if err := json.Unmarshal([]byte(lines[len(lines)-1]), &entry); err != nil || entry.Kind != "checker-review" {
			t.Fatalf("the last line is no review: %v\n%s", err, lines[len(lines)-1])
		}
		plans = append(plans, entry.Plan)
	}
	if plans[0] == "" || plans[0] == plans[1] {
		t.Errorf("the plans are %q, want a digest for each", plans)
	}
}

// TestAReviewThatCannotBeRecordedSaysWhy: a checker with no row, no reviewer
// given, and a review recorded already end the command with nothing written.
// Risk: an ending that writes a line, or says nothing of what to mend.
func TestAReviewThatCannotBeRecordedSaysWhy(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		checker, reviewer, says string
		twice                   bool
	}{
		"no row":           {"no-such", "ann", `names no checker "no-such"`, false},
		"no reviewer":      {"no-loops", "", "--reviewer names the owner who read the files", false},
		"recorded already": {"no-loops", "ann", "is recorded already", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, built, run := reviewBook(t)
			review := []string{"release", "review", c.checker, "--checkers", built, "--reviewer", c.reviewer, "--apply"}
			if c.twice {
				if code, said := run(review...); code != 0 {
					t.Fatalf("the first review: exit %d\n%s", code, said)
				}
			}
			before := readIn(t, dir, "history.jsonl")
			code, said := run(review...)
			if flat := strings.Join(strings.Fields(said), " "); code == 0 || !strings.Contains(flat, c.says) {
				t.Errorf("exit %d, want it to end saying %q\n%s", code, c.says, said)
			}
			if readIn(t, dir, "history.jsonl") != before {
				t.Error("a line was written")
			}
		})
	}
}

// TestAReviewOfARulebookWithAFindingIsNotReady: a rulebook whose rule has a tag
// nothing declares takes no review, and the ending names the finding.
// Risk: a line added to a rulebook that no longer loads clean.
func TestAReviewOfARulebookWithAFindingIsNotReady(t *testing.T) {
	t.Parallel()
	dir, built, run := reviewBook(t)
	rules, err := filepath.Glob(filepath.Join(dir, "*", "base", "rules"))
	if err != nil || len(rules) != 1 {
		t.Fatalf("the rules are in %v: %v", rules, err)
	}
	edit(t, rules[0], "general.jsonl", `"tags":["base",`, `"tags":["base","nothing-declares-it",`)
	before := readIn(t, dir, "history.jsonl")
	code, said := run("release", "review", "no-loops", "--checkers", built, "--reviewer", "ann", "--apply")
	if flat := strings.Join(strings.Fields(said), " "); code == 0 || !strings.Contains(flat, "the rulebook has 1 finding(s)") {
		t.Errorf("exit %d, want it not ready, naming the finding\n%s", code, said)
	}
	if readIn(t, dir, "history.jsonl") != before {
		t.Error("a line was written")
	}
}
