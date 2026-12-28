package coreapi_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

const (
	wiredPreCommit = ".githooks/pre-commit"
	wiredPrePush   = ".githooks/pre-push"
	wiredCI        = ".github/workflows/ci.yml"
	wiredHookLine  = "gragas check"
	wiredCILine    = "gragas check --ci"
)

// wired is a project whose two hooks and whose CI hold init's lines, among
// words the check must never say.
func wired() map[string]string {
	return map[string]string{
		wiredPreCommit: "export TOKEN=s3cret-in-hook\nset -e\ngragas check\n",
		wiredPrePush:   "set -e\ngragas check",
		wiredCI:        ciFile("      - run: " + wiredCILine + "\n"),
	}
}

// wiringOf checks a project whose files are files, with the embedded tier
// table.
func wiringOf(t *testing.T, files map[string]string) model.ProjectCheck {
	t.Helper()
	w, l := projectOf(t, goRules(rule("go.errors.1", "proposed", "task", "lint")), files, "go")
	a := asked()
	a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Writes) != 0 {
		t.Errorf("the check wrote %d files", len(w.Writes))
	}
	return got
}

// notKnown are the rows of got that say a wiring line is not known.
func notKnown(got model.ProjectCheck) []string {
	var out []string
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "is not known") {
			out = append(out, n.Msg)
		}
	}
	return out
}

// TestCheckSaysWhichHookAndCILinesAreMissing: each case changes one thing of
// a wired project, the clean control. A line no file holds is one
// wiring-missing finding whose fix carries the line to paste; a file that
// cannot be read is a row that says why, and no finding.
// Risk: a skipped wiring line passes in silence, or a file gragas could not
// read is called a missing line. Planted failure: the finding dropped, a
// comment taken for the line, or an unread file taken as an empty one.
func TestCheckSaysWhichHookAndCILinesAreMissing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		change  func(map[string]string)
		missing []string // the entities of the findings
		unknown string   // a file the one not-known row names
	}{
		{"wired", func(map[string]string) {}, nil, ""},
		{"the pre-commit line taken out", func(f map[string]string) { f[wiredPreCommit] = "true\n" }, []string{"the pre-commit hook"}, ""},
		{"the line only in a comment", func(f map[string]string) { f[wiredPrePush] = "  # gragas check\n" }, []string{"the pre-push hook"}, ""},
		{"the CI line taken out", func(f map[string]string) { f[wiredCI] = ciFile("      - run: true\n") }, []string{"the CI line"}, ""},
		// git's own hooks are no part of the repository, so no hook is missed there
		{"no file at all", func(f map[string]string) { clear(f) }, []string{"the CI line"}, ""},
		{"a hook manager holds both", func(f map[string]string) {
			delete(f, wiredPreCommit)
			delete(f, wiredPrePush)
			f["lefthook.yml"] = "pre-push:\n  commands:\n    a: {run: gragas check}\n"
		}, nil, ""},
		{"a hook that is a folder", func(f map[string]string) {
			delete(f, wiredPreCommit)
			f[wiredPreCommit+"/x"] = ""
		}, nil, wiredPreCommit},
		{"a file too large to read", func(f map[string]string) { f[wiredCI] = strings.Repeat("a\n", 5<<20) }, nil, wiredCI},
		{"unread beside the line elsewhere", func(f map[string]string) { f["hooks/pre-commit/x"] = "" }, nil, ""},
		{".git is a file, as in a linked worktree", func(f map[string]string) {
			f[".git"] = "gitdir: elsewhere\n"
			f[wiredPreCommit] = ""
		}, []string{"the pre-commit hook"}, ""},
	} {
		files := wired()
		c.change(files)
		got := wiringOf(t, files)
		var missing []string
		for _, f := range ofKind(got, model.GateWiringMissing) {
			// a tracked script is held to set -e too, which is said and fails nothing
			if strings.HasSuffix(f.Fix, ": set -e") {
				if f.Fails() {
					t.Errorf("%s: a missing set -e fails: %+v", c.name, f)
				}
				continue
			}
			missing = append(missing, f.Entity)
			// the CI line of a CI gragas reads alone fails the check
			ci, line := f.Entity == "the CI line", wiredHookLine
			if ci {
				line = wiredCILine
			}
			if fails := ci && c.name != "no file at all"; f.Fails() != fails {
				t.Errorf("%s: the finding of %s fails: %t, want %t", c.name, f.Entity, f.Fails(), fails)
			}
			if ci && c.name == "no file at all" && !strings.Contains(f.Msg, "was not looked for") {
				t.Errorf("%s: a CI gragas reads no file of is said %q", c.name, f.Msg)
			}
			// where no CI is set up there is no file to add to
			start := "add to "
			if ci && c.name == "no file at all" {
				start = "gragas can name no file for this line, "
			}
			if !strings.HasPrefix(f.Fix, start) || !strings.HasSuffix(f.Fix, ": "+line) {
				t.Errorf("%s: the fix %q does not carry the line %q", c.name, f.Fix, line)
			}
			if strings.Contains(f.Msg+f.Fix, "s3cret") {
				t.Errorf("%s: the finding says a word of the file: %+v", c.name, f)
			}
		}
		if !reflect.DeepEqual(missing, c.missing) {
			t.Errorf("%s: missing %v, want %v", c.name, missing, c.missing)
		}
		rows := notKnown(got)
		switch {
		case c.unknown == "" && len(rows) != 0:
			t.Errorf("%s: not known %v, want none", c.name, rows)
		case c.unknown != "" && (len(rows) != 1 || !strings.Contains(rows[0], c.unknown)):
			t.Errorf("%s: not known %v, want one row naming %s", c.name, rows, c.unknown)
		}
	}
}

// TestCheckReadsTheWiringBelowTheFolderOfThePinToo: a project below the
// repository's root has its files looked for in both places.
func TestCheckReadsTheWiringBelowTheFolderOfThePinToo(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for name, text := range wired() {
		files["sub/"+name] = text
	}
	w, l := projectOf(t, goRules(rule("go.errors.1", "proposed", "task", "lint")), files, "go")
	l.Folder = "sub"
	a := asked()
	a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if f := ofKind(got, model.GateWiringMissing); len(f) != 0 {
		t.Errorf("wiring-missing %+v of files below the pin's folder", f)
	}
}

// TestCheckListsASetEATrackedHookLacksAndFailsNothing: a tracked pre-push hook
// with no set -e gets a row that asks for it, and the row fails no run.
func TestCheckListsASetEATrackedHookLacksAndFailsNothing(t *testing.T) {
	t.Parallel()
	files := wired()
	files[wiredPrePush] = "gragas check\n"
	missing := ofKind(wiringOf(t, files), model.GateWiringMissing)
	if len(missing) != 1 || !strings.HasSuffix(missing[0].Fix, ": set -e") || missing[0].Fails() {
		t.Errorf("one row asks set -e of the hook and fails nothing: %+v", missing)
	}
}

// TestCheckSaysThatAHookLineFoundNowhereWasNotLookedFor: a hook whose line is
// in no file of the repository, and whose own place is git's, has a row that
// says so, one for each hook.
// Risk: the hooks pass in silence in a project that keeps none in its files.
func TestCheckSaysThatAHookLineFoundNowhereWasNotLookedFor(t *testing.T) {
	t.Parallel()
	files := wired()
	clear(files)
	rows := wiringOf(t, files).NotChecked
	for _, hook := range []string{"pre-commit", "pre-push"} {
		want := "the line of the " + hook + " hook was not looked for: git's own hook is not in the repository"
		if !slices.ContainsFunc(rows, func(r model.NotChecked) bool { return r.Msg == want }) {
			t.Errorf("no row says %q: %+v", want, rows)
		}
	}
}
