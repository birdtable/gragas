package coreapi

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

type namesReact struct{}

func (namesReact) Read(_ model.Root, p string) ([]model.Dependency, error) {
	if p != "web/package.json" {
		return nil, nil
	}
	return []model.Dependency{{Name: "react"}}, nil
}

type readsNone struct{}

func (readsNone) Read(model.Root, string) ([]model.Dependency, error) {
	return nil, errors.New("unread")
}

// TestAPartSeenThatThePinDoesNotHoldIsARow: one row for each such part and
// none for a part the pin holds. Risk: a project takes up a technology and
// its rules apply to nobody, silently.
func TestAPartSeenThatThePinDoesNotHoldIsARow(t *testing.T) {
	t.Parallel()
	l := project.Loaded{Root: "/proj", PinPath: ".gragas/pin.json", Pin: model.Pin{Tags: []string{"part:go"}}}
	book := model.Book{Signs: []model.Sign{{Dimension: "part", Tag: "go", Pattern: "**/go.mod"}, {Dimension: "part", Tag: "react", Dependency: "react"}}}
	tracked := audit.TrackedFiles{Known: true, Paths: []string{"go.mod", "web/package.json"}}
	said := func(s string) string { return s }
	got := msgs(unfollowedTags(l, book, namesReact{}, tracked, said))
	want := []string{"react: seen in web/package.json (depends on react); the pin does not follow it, so no rule that asks for it alone applies: gragas tags add part:react --apply"}
	if !slices.Equal(got, want) {
		t.Errorf("unfollowedTags = %q, want %q", got, want)
	}
	rows := unfollowedTags(l, book, readsNone{}, tracked, said)
	if len(rows) != 2 || rows[0].Msg != "read the dependencies of go.mod: unread; no tag was looked for in it" {
		t.Errorf("unfollowedTags with no manifest read = %v", rows)
	}
	if rows := unfollowedTags(l, model.Book{}, namesReact{}, tracked, said); len(rows) != 0 {
		t.Errorf("unfollowedTags with no signs = %v", rows)
	}
}

func msgs(rows []model.NotChecked) []string {
	var out []string
	for _, row := range rows {
		out = append(out, row.Msg)
	}
	return out
}

// TestATagOfAnyDimensionThatThePinLacksIsARow: a made-up rulebook with a
// library dimension, shown by a file, and a framework one, shown by a
// dependency, has a row for each tag shown that the pin neither declares nor
// implies. Risk: the rules of a dimension the code does not name apply to
// nobody, silently.
// Planted failure: the signs of parts alone are looked for.
func TestATagOfAnyDimensionThatThePinLacksIsARow(t *testing.T) {
	t.Parallel()
	book := model.Book{
		Signs: []model.Sign{
			{Dimension: "framework", Tag: "react", Dependency: "react"},
			{Dimension: "library", Tag: "charts", Pattern: "**/charts.json"},
		},
		Vocabulary: model.Vocabulary{Tags: []model.VocabularyTag{
			{ID: "react", Dimension: "framework"},
			{ID: "charts", Dimension: "library"},
			{ID: "dash", Dimension: "library", Implies: []string{"charts"}},
		}},
	}
	tracked := audit.TrackedFiles{Known: true, Paths: []string{"web/charts.json", "web/package.json"}}
	said := func(s string) string { return s }
	row := func(tags ...string) []string {
		l := project.Loaded{Root: "/proj", PinPath: ".gragas/pin.json", Pin: model.Pin{Tags: tags}}
		return msgs(unfollowedTags(l, book, namesReact{}, tracked, said))
	}
	react := "framework:react: seen in web/package.json (depends on react); the pin does not follow it, so no rule that asks for it alone applies: gragas tags add framework:react --apply"
	charts := "library:charts: seen in web/charts.json; the pin does not follow it, so no rule that asks for it alone applies: gragas tags add library:charts --apply"
	for name, c := range map[string]struct{ tags, want []string }{
		"a pin with neither":            {nil, []string{react, charts}},
		"a pin with one":                {[]string{"framework:react"}, []string{charts}},
		"a tag another one implies":     {[]string{"framework:react", "library:dash"}, nil},
		"one name in another dimension": {[]string{"part:react", "library:charts"}, []string{react}},
	} {
		if got := row(c.tags...); !slices.Equal(got, c.want) {
			t.Errorf("%s: unfollowedTags = %q, want %q", name, got, c.want)
		}
	}
}

// TestTheRowsWordsHoldForARuleThatNamesTwoTagsOfOneDimension: the pin holds one
// of the two, so the rule applies while the other is said as not followed; the
// words speak of a rule that asks for that one alone, which does not apply.
// Planted failure: the row says none of the tag's rules applies.
func TestTheRowsWordsHoldForARuleThatNamesTwoTagsOfOneDimension(t *testing.T) {
	t.Parallel()
	book := model.Book{Signs: []model.Sign{{Dimension: "library", Tag: "charts", Pattern: "**/charts.json"}}}
	tags := []string{"part:base", "library:maps"}
	l := project.Loaded{Root: "/proj", PinPath: ".gragas/pin.json", Pin: model.Pin{Tags: tags}}
	rows := msgs(unfollowedTags(l, book, namesReact{}, audit.TrackedFiles{Known: true, Paths: []string{"charts.json"}}, func(s string) string { return s }))
	if len(rows) != 1 || !strings.Contains(rows[0], "no rule that asks for it alone applies") {
		t.Fatalf("unfollowedTags = %q", rows)
	}
	scope := project.DeclaredScope(book, tags)
	for name, c := range map[string]struct {
		asks []string
		want project.Verdict
	}{
		"both of the dimension": {[]string{"library:charts", "library:maps"}, project.InScope},
		"the one seen alone":    {[]string{"library:charts"}, project.Applied{}.Verdict},
	} {
		if got := scope.Applies(model.Rule{ID: "base.general.1", Scope: &model.RuleScope{Tags: c.asks}}).Verdict; got != c.want {
			t.Errorf("%s: verdict %v, want %v", name, got, c.want)
		}
	}
}
