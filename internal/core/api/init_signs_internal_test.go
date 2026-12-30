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

func (namesReact) Module(model.Root, string) (string, error) { return "", nil }
func (namesReact) Requires(string, []byte) (model.DependencyManifest, bool, error) {
	return model.DependencyManifest{}, false, nil
}

func (namesReact) Read(_ model.Root, p string) ([]model.Dependency, error) {
	if p != "web/package.json" {
		return nil, nil
	}
	return []model.Dependency{{Name: "react"}}, nil
}

type readsNone struct{}

func (readsNone) Module(model.Root, string) (string, error) { return "", nil }
func (readsNone) Requires(string, []byte) (model.DependencyManifest, bool, error) {
	return model.DependencyManifest{}, false, nil
}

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
	got := msgs(unfollowedTags(l, book, namesReact{}, tracked, said, spacedLine))
	want := []string{"react: seen in web/package.json (depends on react); the pin does not follow it, so no rule that asks for it alone applies: gragas tags add part:react --apply"}
	if !slices.Equal(got, want) {
		t.Errorf("unfollowedTags = %q, want %q", got, want)
	}
	rows := unfollowedTags(l, book, readsNone{}, tracked, said, spacedLine)
	if len(rows) != 2 || rows[0].Msg != "read the dependencies of go.mod: unread; no tag was looked for in it" {
		t.Errorf("unfollowedTags with no manifest read = %v", rows)
	}
	if rows := unfollowedTags(l, model.Book{}, namesReact{}, tracked, said, spacedLine); len(rows) != 0 {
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
		return msgs(unfollowedTags(l, book, namesReact{}, tracked, said, spacedLine))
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

// TestABasePartAnotherTagImpliesIsFollowed: check names no base part the pin
// has by implication. Planted failure: only the parts the pin writes count.
func TestABasePartAnotherTagImpliesIsFollowed(t *testing.T) {
	t.Parallel()
	book := model.Book{
		Structure: model.Structure{Layers: []model.Layer{{Slug: project.BaseLayer, Parts: []model.Part{{Slug: "git"}}}}},
		Vocabulary: model.Vocabulary{Tags: []model.VocabularyTag{
			{ID: "git", Dimension: "part"},
			{ID: "react", Dimension: "framework", Implies: []string{"git"}},
		}},
	}
	for tag, want := range map[string]int{"framework:react": 0, "part:git": 0, "framework:other": 1} {
		l := project.Loaded{PinPath: ".gragas/pin.json", Pin: model.Pin{Tags: []string{tag}}}
		if got := baseLeftOutRows(book, l); len(got) != want {
			t.Errorf("%s: rows %v, want %d", tag, msgs(got), want)
		}
	}
}

// TestThePlanNamesNoBasePartAnyTagImplies: init reads every tag of the pin it
// writes, as check then does. Planted failure: only the parts and kinds are
// read, so a part that a framework implies is said as not followed.
func TestThePlanNamesNoBasePartAnyTagImplies(t *testing.T) {
	t.Parallel()
	book := model.Book{
		Structure: model.Structure{Layers: []model.Layer{{Slug: project.BaseLayer, Parts: []model.Part{{Slug: "git"}}}}},
		Vocabulary: model.Vocabulary{Tags: []model.VocabularyTag{
			{ID: "react", Dimension: "framework", Implies: []string{"git"}}, {ID: "git", Dimension: model.PartDimension},
		}},
	}
	if got := (ProjectInit{Others: []string{"framework:react"}}).baseLeftOut(book); got != "" {
		t.Errorf("a framework implies the part: %q", got)
	}
	if got := (ProjectInit{Others: []string{"framework:other"}}).baseLeftOut(book); got == "" {
		t.Error("nothing implies the part, and it is not named")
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
	rows := msgs(unfollowedTags(l, book, namesReact{}, audit.TrackedFiles{Known: true, Paths: []string{"charts.json"}}, func(s string) string { return s }, spacedLine))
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

// spacedLine stands in for the line maker: a word with a space is quoted.
func spacedLine(argv []string) (string, error) {
	words := slices.Clone(argv)
	for i, w := range words {
		if strings.Contains(w, " ") {
			words[i] = "'" + w + "'"
		}
	}
	return strings.Join(words, " "), nil
}

// TestALineThatHoldsATagQuotesItOrIsNotSaid: the two lines that name a tag of
// the rulebook, check's row and the refusal's next step, quote a tag that a
// shell would read as more than one word, and leave the line out where a
// listed name would be in it. Risk: a person pastes a line in which a
// rulebook's tag runs a command of its own.
// Planted failure: the tag is joined into the line as it stands.
func TestALineThatHoldsATagQuotesItOrIsNotSaid(t *testing.T) {
	t.Parallel()
	const hostile = "a; touch b"
	l := project.Loaded{Root: "/proj", PinPath: ".gragas/pin.json"}
	book := model.Book{Signs: []model.Sign{{Dimension: "library", Tag: hostile, Pattern: "**/x.json"}}}
	tracked := audit.TrackedFiles{Known: true, Paths: []string{"x.json"}}
	said := func(s string) string { return s }
	hidden := func(s string) string { return strings.ReplaceAll(s, "touch", "[name]") }
	row := msgs(unfollowedTags(l, book, namesReact{}, tracked, said, spacedLine))
	if len(row) != 1 || !strings.HasSuffix(row[0], ": gragas tags add 'library:a; touch b' --apply") {
		t.Errorf("row = %q, want the tag quoted", row)
	}
	row = msgs(unfollowedTags(l, book, namesReact{}, tracked, hidden, spacedLine))
	if len(row) != 1 || strings.Contains(row[0], "touch") || strings.Contains(row[0], "gragas tags") {
		t.Errorf("row with a listed name = %q, want it hidden and no line", row)
	}
	declared := []string{"library:" + hostile}
	at := PlacesAsk{Tag: hostile, Project: ProjectAsk{Line: spacedLine}}
	ref, err := unknownTag(declared, at, said)
	if err != nil || ref.Hint() != "gragas tags add 'library:a; touch b'" {
		t.Errorf("unknownTag = %+v, %v, want the tag quoted", ref, err)
	}
	ref, err = unknownTag(declared, at, hidden)
	if err != nil || ref.Hint() != "gragas status" || strings.Contains(ref.Observed(), "touch") {
		t.Errorf("unknownTag with a listed name = %+v, %v, want it hidden and no line", ref, err)
	}
}
