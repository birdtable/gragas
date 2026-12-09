package coreapi_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

const (
	copyPath    = ".gragas/copies/golangci-lint/golangci.yml"
	copyShipped = "linters:\n  enable: [errcheck]\n"
)

// copiedCheck checks a project whose files are files and whose lock holds
// the copy at copyPath by the digest of copyShipped; with no lock, when lock
// is false.
func copiedCheck(t *testing.T, files map[string]string, lock bool) model.ProjectCheck {
	t.Helper()
	files["Taskfile.yml"] = taskfileWith
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	if lock {
		l.Records.Lock = &model.ProjectLock{Copied: []model.Digested{{Name: copyPath, Digest: digest.Prefixed([]byte(copyShipped))}}}
	}
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Writes) != 0 {
		t.Errorf("the check wrote %d files", len(w.Writes))
	}
	return got
}

// copyRows are the rows of got that say a copy was not checked.
func copyRows(got model.ProjectCheck) []model.NotChecked {
	var out []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "copied preset") {
			out = append(out, n)
		}
	}
	return out
}

// TestCheckFindsAnEditedCopy: each case has its plant and its clean control.
// A copy whose bytes differ from the ones shipped, by a byte or by a line
// ending, is an edited copy, and so is a copy that is gone; the copy as
// shipped is not, nor is a project with no lock. The finding names the copy's
// path and never refuses the run, which still ends done.
// Planted failure: an edited or removed copy is passed over, or the copy as
// shipped is reported.
func TestCheckFindsAnEditedCopy(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		files map[string]string
		lock  bool
		want  []string
	}{
		{"as shipped", map[string]string{copyPath: copyShipped}, true, nil},
		{"one line edited", map[string]string{copyPath: "linters:\n  enable: [errcheck, govet]\n"}, true, []string{"gone=false"}},
		{"line endings changed", map[string]string{copyPath: strings.ReplaceAll(copyShipped, "\n", "\r\n")}, true, []string{"gone=false"}},
		{"gone", map[string]string{}, true, []string{"gone=true"}},
		{"no lock", map[string]string{copyPath: "edited\n"}, false, nil},
	} {
		got := copiedCheck(t, c.files, c.lock)
		var says []string
		for _, f := range ofKind(got, model.GateEditedCopy) {
			if f.File != copyPath || f.Entity != "copied preset "+copyPath || f.Fix == "" {
				t.Errorf("%s: the finding %+v does not name the copy", c.name, f)
			}
			says = append(says, "gone="+strconv.FormatBool(strings.Contains(f.Msg, "gone")))
		}
		if !slices.Equal(says, c.want) {
			t.Errorf("%s: edited copies %q, want %q", c.name, says, c.want)
		}
		if rows := copyRows(got); len(rows) != 0 {
			t.Errorf("%s: copy rows %+v, want none", c.name, rows)
		}
		if got.Word() != model.Done {
			t.Errorf("%s: the check ends %q, want done", c.name, got.Word())
		}
	}
}

// TestAnEditedCopyEndsTheRunOnlyWhenFailOnNamesIt: an edited copy is a
// fidelity fact; --fail-on edited-copy alone makes it end the run.
func TestAnEditedCopyEndsTheRunOnlyWhenFailOnNamesIt(t *testing.T) {
	t.Parallel()
	got := copiedCheck(t, map[string]string{copyPath: "edited\n"}, true)
	if got.FailOn(nil) || got.FailOn([]model.GateKind{model.GateBaselineGrown}) {
		t.Error("an edited copy ends the run with no --fail-on edited-copy")
	}
	if !got.FailOn([]model.GateKind{model.GateEditedCopy}) {
		t.Error("--fail-on edited-copy passes an edited copy by")
	}
}

// TestACopyThatCannotBeReadIsARow: a copy that is there and cannot be read (a
// folder at its path) is not judged; a row says so, naming no tool, and the
// check still ends done.
// Planted failure: a copy that could not be read passes in silence, or is
// reported as edited.
func TestACopyThatCannotBeReadIsARow(t *testing.T) {
	t.Parallel()
	got := copiedCheck(t, map[string]string{copyPath + "/inner": "x"}, true)
	rows := copyRows(got)
	if len(rows) != 1 || rows[0].Tool != "" || !strings.Contains(rows[0].Msg, "copied preset "+copyPath) || !strings.Contains(rows[0].Msg, "cannot be read") {
		t.Errorf("copy rows %+v, want one naming the copy", rows)
	}
	if f := ofKind(got, model.GateEditedCopy); len(f) != 0 {
		t.Errorf("edited copies %+v of a copy not read", f)
	}
	if got.Word() != model.Done {
		t.Errorf("the check ends %q, want done", got.Word())
	}
}
