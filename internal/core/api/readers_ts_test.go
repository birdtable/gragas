package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// The shipped readers file has a row for each TypeScript tool whose plugin
// is pinned, so gragas check reads a project's tsconfig.json and ESLint
// config and does not report every TS and ESLint binding as not checked.
// Planted failure: a missing row, or a legacy eslintrc name, fails here.
// Risk: a binding of the TS rules goes unread for want of a row.
func TestTheShippedReadersHoldARowForTscAndForEslint(t *testing.T) {
	t.Parallel()
	rd := coreapi.LoadReaders(embedded(t).Ports().Assets)
	if rd.Refused != "" {
		t.Fatalf("the shipped readers file is refused: %s", rd.Refused)
	}
	row := func(tool string) (coreapi.Reader, bool) {
		i := slices.IndexFunc(rd.Rows, func(r coreapi.Reader) bool { return r.Tool == tool })
		if i < 0 {
			return coreapi.Reader{}, false
		}
		return rd.Rows[i], true
	}
	tsc, ok := row("tsc")
	if !ok || tsc.Kind != "count-only" || len(tsc.Files) > 0 {
		t.Errorf("the tsc row = %+v, %v; want a row that counts only: its plugin names the config", tsc, ok)
	}
	es, ok := row("eslint")
	if !ok || es.Kind != "entries" {
		t.Fatalf("the eslint row = %+v, %v; want kind entries", es, ok)
	}
	for _, f := range es.Files {
		if len(f) < len("eslint.config.") || f[:len("eslint.config.")] != "eslint.config." {
			t.Errorf("the eslint row names %q: ESLint 10 reads flat config only, and its plugin refuses a legacy file", f)
		}
	}
	if len(es.Files) == 0 {
		t.Errorf("the eslint row names no file")
	}
}

// TestTheShippedReadersListTheToolsCheckKnows: the tools whose configs check
// reads, and those it knows to take none, in the order they are reported.
// Planted failure: a row is lost or changes its kind with nothing to say so.
func TestTheShippedReadersListTheToolsCheckKnows(t *testing.T) {
	t.Parallel()
	rd := coreapi.LoadReaders(embedded(t).Ports().Assets)
	if rd.Refused != "" {
		t.Fatalf("the shipped readers file is refused: %s", rd.Refused)
	}
	var got []string
	for _, r := range rd.Rows {
		got = append(got, r.Tool+" "+r.Kind)
	}
	want := []string{
		"golangci-lint count-only", "tsc count-only", "eslint entries", "go no-config", "ast-grep count-only", "conftest entries", "gitleaks count-only",
		"prettier count-only", "stylelint count-only", "html-validate count-only",
		"task task-names", "goreleaser yaml-keys", "changie yaml-keys", "gragas os-files", "gragas os-boundary",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the shipped readers are %q, want %q", got, want)
	}
}
