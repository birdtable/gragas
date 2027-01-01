package coreapi

import (
	"maps"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnEndingReadOnlyWhereNamedIsNamed: an entry with no files of its own
// covers the files of an ending its tool reads only where named, where a rule
// of the entry names it and there are such files, and no other entry changes.
// Risk: a rule that names .astro is held in no .astro file, with nothing said,
// or a project with none gets another config.
func TestAnEndingReadOnlyWhereNamedIsNamed(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "web.astro.1", Files: []string{"**/*.ts", "**/*.astro"}},
		{ID: "web.script.1", Files: []string{"**/*.ts"}},
		{ID: "web.scoped.1", Files: []string{"**/*.astro"}, Scope: &model.RuleScope{Paths: []string{"app/**"}}},
	}
	entry := func(key string, rule model.RuleID) link.Entry {
		return link.Entry{Binding: model.Binding{Tool: "standin", Target: "source", Key: key, Severity: "error"}, Rules: []model.RuleID{rule}}
	}
	entries := []link.Entry{entry("a", "web.astro.1"), entry("b", "web.script.1"), entry("c", "web.scoped.1")}
	m := plugin.Tool{ToolVersions: ">=1.0.0 <2.0.0", Build: &plugin.ManifestBuild{},
		FileEndings: &plugin.FileEndings{ByDefault: []string{".ts"}, WhereNamed: []string{".astro"}}}
	req, _, err := releaseBuild(model.Book{Rules: rules}, "standin", m, nil, entries)
	if err != nil {
		t.Fatal(err)
	}
	files := func(packages []plugin.BuildPackage) map[string][]string {
		out := map[string][]string{}
		for _, e := range packages[0].Entries {
			out[e.Key] = e.Files
		}
		return out
	}
	scoped, named := []string{"app/**"}, []string{"**", "**/*.astro"}
	none := m
	none.FileEndings = nil
	unnamed, _, err := releaseBuild(model.Book{Rules: rules}, "standin", none, nil, entries)
	if err != nil {
		t.Fatal(err)
	}
	plain := unnamed.Packages
	for name, c := range map[string]struct {
		got  []plugin.BuildPackage
		want []string
	}{
		"a release":            {req.Packages, named},
		"a project with one":   {namedEndings(m, rules, func(string) bool { return true }, plain), named},
		"a project with none":  {namedEndings(m, rules, func(string) bool { return false }, plain), nil},
		"nothing asked":        {namedEndings(m, rules, nil, plain), nil},
		"a plugin with no say": {namedEndings(plugin.Tool{}, rules, func(string) bool { return true }, plain), nil},
	} {
		got := files(c.got)
		if !slices.Equal(got["a"], c.want) || len(got["b"]) != 0 || !slices.Equal(got["c"], scoped) {
			t.Errorf("%s: the entries cover %q, want a %q, b all, c %q", name, got, c.want, scoped)
		}
	}
	if got := files(plain); len(got["a"]) != 0 {
		t.Errorf("the packages given were changed: %q", got)
	}
}

// TestAnEndingNoLinterListsIsNamed: an ending of a rule's files is a gap where
// the project tracks it and no linter of the rule lists it; a linter that lists
// nothing leaves it unknown, and one that reads it closes it. Risk: a rule is
// read as held in files no linter opens.
func TestAnEndingNoLinterListsIsNamed(t *testing.T) {
	t.Parallel()
	ruled := map[string]map[string][]string{}
	rule := func(id model.RuleID, files []string, tools ...string) model.Rule {
		for _, tool := range tools {
			if ruled[tool] == nil {
				ruled[tool] = map[string][]string{}
			}
			ruled[tool]["."] = append(ruled[tool]["."], string(id))
		}
		return model.Rule{ID: id, Files: files}
	}
	reads := map[string]*plugin.FileEndings{
		"says":  {ByDefault: []string{".ts"}, WhereNamed: []string{".astro"}},
		"also":  {ByDefault: []string{".css"}},
		"quiet": nil,
	}
	scoped := rule("a.scoped.1", []string{"**/*.astro"}, "says")
	scoped.Scope = &model.RuleScope{Paths: []string{"app/**"}}
	got := gapsOf([]model.Rule{
		rule("a.gap.1", []string{"**/*.ts", "**/*.scss", "**/*.astro"}, "says"),
		rule("a.two.1", []string{"**/*.css"}, "says", "also"),
		rule("a.quiet.1", []string{"**/*.go", "**/*.ts"}, "says", "quiet"),
		rule("a.untracked.1", []string{"**/*.py"}, "says"),
		rule("a.whole.1", []string{"repository"}, "says"),
		scoped,
	}, ruled, reads, func(ending string) bool { return ending != ".py" })
	want := map[model.RuleID][]string{"a.gap.1": {".scss"}, "a.scoped.1": {".astro"}}
	if !maps.EqualFunc(got.unread, want, slices.Equal) {
		t.Errorf("unread = %q, want %q", got.unread, want)
	}
	if !maps.EqualFunc(got.unknown, map[string][]string{"quiet": {".go"}}, slices.Equal) {
		t.Errorf("unknown = %q, want quiet .go alone", got.unknown)
	}
}

// TestTheBuildSaysWhatNoLinterReads: a rule whose linters all say what they
// read is named as not done in the files none lists, and a linter that says
// nothing gets one line. Risk: a build leaves files unheld without a word.
func TestTheBuildSaysWhatNoLinterReads(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{
		{ID: "a.gap.1", Files: []string{"**/*.css"}},
		{ID: "a.quiet.1", Files: []string{"**/*.go"}},
	}}
	to := toPlace{
		ruled: map[string]map[string][]string{"says": {".": {"a.gap.1"}}, "quiet": {".": {"a.quiet.1"}}},
		reads: map[string]*plugin.FileEndings{"says": {ByDefault: []string{".ts"}}, "quiet": nil},
	}
	ownSettings{say: asIs}.noteEndings(projectBooked{book: book, tracks: func(string) bool { return true }}, &to)
	want := []string{
		"a.gap.1 is not done in .css files: says can't read them",
		"it isn't known whether quiet reads .go files, which a rule of its names: its plugin doesn't say which it reads",
	}
	if !slices.Equal(to.notes, want) || len(to.said) != len(want) {
		t.Errorf("notes = %q, said %d, want %q", to.notes, len(to.said), want)
	}
}

// TestCheckSaysByEndingAndHoldsNothingUnread: check names the endings a rule is
// held in and those it is not, ends no run by it, and counts a rule no linter
// reads a file of as not held by its linter. Risk: a run reads as all held.
func TestCheckSaysByEndingAndHoldsNothingUnread(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{
		{ID: "a.part.1", Files: []string{"**/*.ts", "**/*.css"}},
		{ID: "a.none.1", Files: []string{"**/*.css"}},
	}}
	unlinted := map[model.RuleID][]string{}
	c := placedCheck{
		in: projectBooked{book: book, tracks: func(string) bool { return true }}, unlinted: unlinted,
		ruled: map[string]map[string][]string{"says": {".": {"a.part.1", "a.none.1"}}},
		reads: map[string]*plugin.FileEndings{"says": {ByDefault: []string{".ts"}}},
	}
	c.sayEndings()
	want := "rules not held in every file they name, since their linters can't read them all (2): " +
		"a.none.1 is held in no file, not in .css; a.part.1 is held in .ts, not in .css"
	if len(c.out.NotChecked) != 1 || c.out.NotChecked[0].Msg != want || c.out.NotChecked[0].Tool != "" {
		t.Errorf("rows = %+v, want one that names no tool: %q", c.out.NotChecked, want)
	}
	why := notHeldIn(holdsFrom{unlinted: unlinted})
	b := model.Binding{Tool: "says", Key: "k"}
	if got := why("a.none.1", b); got != whyNoEnding {
		t.Errorf("a.none.1 = %q, want %q", got, whyNoEnding)
	}
	if got := why("a.part.1", b); got == whyNoEnding {
		t.Errorf("a.part.1 is held in .ts, yet said %q", got)
	}
}

// TestEachEndingOfASetCounts: a glob's sets are written out, and a form that is
// not read is said so. Risk: a rule that writes its endings as a set is never
// widened and never named.
func TestEachEndingOfASetCounts(t *testing.T) {
	t.Parallel()
	for glob, want := range map[string][]string{
		"**/*.{ts,astro}": {".astro", ".ts"}, "**/*.[jt]s": {".js", ".ts"}, "{app,lib}/**/*.{ts,ts}": {".ts"},
		"**/{*.css,*.{scss,sass}}": {".css", ".sass", ".scss"}, "**/*.TS": {".ts"}, "**/*": nil, "**/*.*": nil, "repository": nil,
	} {
		if got, read := endingsOf(glob); !read || !slices.Equal(got, want) {
			t.Errorf("endingsOf(%q) = %q, %v, want %q", glob, got, read, want)
		}
	}
	for _, glob := range []string{"**/*.{ts", "**/*.ts}", "**/*.[a-z]s", "**/*.[!j]s", "**/*.t?", "**/*.{a,b,c,d}{a,b,c,d}{a,b,c,d}{a,b}"} {
		if _, read := endingsOf(glob); read {
			t.Errorf("endingsOf(%q) was read, want it said as not known", glob)
		}
	}
	to := toPlace{ruled: map[string]map[string][]string{"says": {".": {"a.odd.1"}}}, reads: map[string]*plugin.FileEndings{"says": nil}}
	book := model.Book{Rules: []model.Rule{{ID: "a.odd.1", Files: []string{"**/*.[a-z]s"}}}}
	ownSettings{say: asIs}.noteEndings(projectBooked{book: book, tracks: func(string) bool { return true }}, &to)
	if want := []string{"it isn't known which file endings a.odd.1 names by **/*.[a-z]s"}; !slices.Equal(to.notes, want) {
		t.Errorf("notes = %q, want %q", to.notes, want)
	}
}

// TestFilesThatCannotBeListedAreSaid: where the tracked files can't be listed,
// the build says a line and check a row. Risk: every ending reads as one the
// project has none of, in silence.
func TestFilesThatCannotBeListedAreSaid(t *testing.T) {
	t.Parallel()
	has, listed := trackedEndings(t.Context(), "", nil)
	if has(".ts") || listed() {
		t.Fatalf("has = %v, listed = %v, want neither", has(".ts"), listed())
	}
	in := projectBooked{book: model.Book{Rules: []model.Rule{{ID: "a.b.1", Files: []string{"**/*.ts"}}}}, tracks: has, listed: listed}
	ruled := map[string]map[string][]string{"says": {".": {"a.b.1"}}}
	to := toPlace{ruled: ruled}
	ownSettings{say: asIs}.noteEndings(in, &to)
	if want := []string{unlistedSaid}; !slices.Equal(to.notes, want) {
		t.Errorf("notes = %q, want %q", to.notes, want)
	}
	c := placedCheck{in: in, ruled: ruled}
	c.sayEndings()
	if len(c.out.NotChecked) != 1 || c.out.NotChecked[0].Msg != unlistedSaid {
		t.Errorf("rows = %+v, want one: %q", c.out.NotChecked, unlistedSaid)
	}
}
