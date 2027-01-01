package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestCheckIsRedOverAWaitingRuleOnceItsMarkIsSeen: the check reads the
// project's own files for the mark, and names the file it saw.
//
// Risk: the rule waits in silence in a project that has what it is about.
func TestCheckIsRedOverAWaitingRuleOnceItsMarkIsSeen(t *testing.T) {
	t.Parallel()
	e := placedWorldOf(t, "\n", nil, map[string]string{"src/page.tsx": "export const Page = 1\n"}, func(book *model.Book) {
		at := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return r.ID == "go.errors.1" })
		rule := &book.Rules[at]
		rule.Status, rule.Strength = model.Active, model.Must
		rule.Bindings[0].ShownBy = []model.ShownMark{{Path: "**/*.tsx"}}
	})
	got, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
	if err != nil {
		t.Fatal(err)
	}
	asked := ofKind(got, model.GateNotJudged)
	if got.NotJudged() != 1 || len(asked) != 1 || !strings.Contains(asked[0].Msg, "waits for views, and src/page.tsx is there") {
		t.Errorf("%d not judged: %+v", got.NotJudged(), got.Findings)
	}
}

// TestCheckReadsTheFilesARuleIsAbout: a rule says its own files in the rules
// table, so a book loaded from its tables gives both answers that ask for them.
//
// Risk: a project with no such file is red, and a wrong pattern of a place is
// quiet.
func TestCheckReadsTheFilesARuleIsAbout(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files  string
		places map[string]any
		want   string
		ends   bool
	}{
		"no file to judge":     {files: "**/*.rs", want: "go.errors.1 has no file to judge yet (**/*.rs)"},
		"a place with 0 files": {files: "**/*.tsx", places: map[string]any{"views": []any{"a/**"}}, want: "go.errors.1 not checked in full: the place views (a/**) takes in no tracked file", ends: true},
	} {
		e := placedWorldOf(t, "\n", c.places, map[string]string{"src/page.tsx": "export const Page = 1\n"}, func(book *model.Book) {
			at := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return r.ID == "go.errors.1" })
			rule := &book.Rules[at]
			rule.Status, rule.Strength, rule.Files = model.Active, model.Must, []string{c.files}
			rule.Bindings[0].ShownBy = []model.ShownMark{{Path: "**/*.tsx"}}
		})
		got, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, c.want) })
		if at >= 0 && c.ends && (got.Word() != model.NotReady || got.NotChecked[at].Cause != model.CauseEmptyPlace) {
			t.Errorf("%s: the run ends %s with the cause %q", name, got.Word(), got.NotChecked[at].Cause)
		}
		if at < 0 {
			t.Errorf("%s: no %q among %+v; findings %+v", name, c.want, got.NotChecked, got.Findings)
		}
	}
}
