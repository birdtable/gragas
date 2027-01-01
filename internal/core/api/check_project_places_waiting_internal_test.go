package coreapi

import (
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAWaitingMustRuleIsRedOnlyWhereSomethingShowsItsPlace: what check says of
// a must rule that waits, in the order the answers are asked in.
//
// Risk: a project is red over a thing it does not have, or one it has is left
// unjudged in silence.
func TestAWaitingMustRuleIsRedOnlyWhereSomethingShowsItsPlace(t *testing.T) {
	t.Parallel()
	const id = model.RuleID("a.b.1")
	views := model.ShownMark{Path: "**/views/**/*.tsx"}
	swr := model.ShownMark{Dependency: "swr"}
	page := markLook{paths: []string{"src/page.tsx"}}
	for name, c := range map[string]struct {
		old, unknown      bool
		scope             []string
		marks             [][]model.ShownMark
		look              markLook
		missing, standing string
	}{
		"a release with no marks": {old: true, look: page,
			standing: "this rulebook release has no marks for a place"},
		"files not listed": {unknown: true, marks: [][]model.ShownMark{{views}},
			missing: "the project's files could not be listed"},
		"a manifest not read": {marks: [][]model.ShownMark{{views}}, look: markLook{unread: []string{"package.json could not be read"}},
			missing: "package.json could not be read"},
		"no file of the rule's": {scope: []string{"**/*.tsx"}, marks: [][]model.ShownMark{nil}, look: markLook{paths: []string{"a.ts"}},
			standing: "has no file to judge yet (**/*.tsx); it asks for views with the first one"},
		"a rule of the repository": {scope: []string{"repository"}, marks: [][]model.ShownMark{nil}, look: page,
			missing: "waits for views"},
		"a binding with no mark": {scope: []string{"**/*.tsx"}, marks: [][]model.ShownMark{nil}, look: page,
			missing: "src/page.tsx is among its files"},
		"a file seen": {marks: [][]model.ShownMark{{views}}, look: markLook{paths: []string{"src/views/a.tsx"}},
			missing: "src/views/a.tsx is there"},
		"a dependency seen": {marks: [][]model.ShownMark{{swr}}, look: markLook{deps: []project.Dependency{{Name: "swr", Manifest: "package.json"}}},
			missing: "package.json depends on swr"},
		"the second binding's mark seen": {marks: [][]model.ShownMark{{swr}, {views}}, look: markLook{paths: []string{"src/views/a.tsx"}},
			missing: "src/views/a.tsx is there"},
		"nothing seen": {scope: []string{"**/*.tsx"}, marks: [][]model.ShownMark{{views, swr}}, look: page,
			standing: "nothing shows that the project has views (looked for: **/views/**/*.tsx, the dependency swr). If it has them, name views"},
	} {
		rule := model.Rule{ID: id}
		if c.scope != nil {
			rule.Files = c.scope
		}
		var waiting []model.Binding
		for _, m := range c.marks {
			waiting = append(waiting, model.Binding{ShownBy: m})
		}
		book := model.Book{Rules: []model.Rule{rule}}
		if !c.old {
			book.Rules = append(book.Rules, model.Rule{ID: "a.b.2", Bindings: []model.Binding{{ShownBy: []model.ShownMark{swr}}}})
		}
		missing, standing := weighWaiting(book, id, []string{"views"}, waiting, waitingLook{known: !c.unknown, look: func() markLook { return c.look }})
		if (c.missing == "") != (missing == "") || !strings.Contains(missing, c.missing) || (c.standing == "") != (standing == "") || !strings.Contains(standing, c.standing) {
			t.Errorf("%s: missing %q standing %q", name, missing, standing)
		}
	}
}

// TestNoLockedFileAndNoToolConfigIsWhatARuleIsAbout: what init puts in an empty
// folder is not what a waiting rule is about.
//
// Risk: an empty project is red over the config init asked for.
func TestNoLockedFileAndNoToolConfigIsWhatARuleIsAbout(t *testing.T) {
	t.Parallel()
	lock := &model.LockRecord{Tools: []model.LockFile{{Path: "tools/held.mjs"}}}
	configs := []audit.Source{{Files: []string{"eslint.config.mjs"}}}
	got := aboutFiles([]string{"web/tools/held.mjs", "web/eslint.config.mjs", "web/my-eslint.config.mjs", "web/a/tools/held.mjs", "other/a.mjs"}, "web", lock, configs)
	if want := []string{"web/my-eslint.config.mjs", "web/a/tools/held.mjs"}; !slices.Equal(got, want) {
		t.Errorf("about %q, want %q", got, want)
	}
}

// TestANamedPlaceThatTakesInNoFileIsSaid: a place named where no file
// lies holds its rules nowhere, so for a required rule in force it ends the run,
// and for any other it is a line.
//
// Risk: a wrong pattern holds a required rule nowhere and the run stays green.
func TestANamedPlaceThatTakesInNoFileIsSaid(t *testing.T) {
	t.Parallel()
	bd := model.Binding{Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"}}
	rule := model.Rule{ID: "a.b.1", Status: model.Active, Strength: model.Must, Files: []string{"**/*.tsx"}, Bindings: []model.Binding{bd}}
	place := model.Place{ID: "views", Shape: "paths", Example: `["a"]`}
	named := map[string]any{"views": []any{"src/views/**"}}
	elsewhere := []string{"web/src/screens/a.tsx"}
	goldens := "cmd/{command}/testdata/{kind}.golden"
	exempt := func(p *model.Place) { p.Exempts = true }
	exemptSet := func(p *model.Place) {
		*p = model.Place{ID: "libs", Shape: "sets", Exempts: true, Example: `{"mail":["lib/**"]}`}
	}
	groupFill := func(r *model.Rule) {
		r.Bindings = []model.Binding{{Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "libs.mail"}}}
	}
	holed := func(p *model.Place) { p.Example = `["` + goldens + `"]` }
	views := func(pattern string) map[string]any { return map[string]any{"views": []any{pattern}} }
	for name, c := range map[string]struct {
		rule   func(*model.Rule)
		place  func(*model.Place)
		pinned map[string]any
		paths  []string
		line   bool
		ends   bool
		says   string
	}{
		"named elsewhere":          {pinned: named, paths: elsewhere, line: true, ends: true},
		"a rule of the project":    {rule: func(r *model.Rule) { r.Files = []string{"repository"} }, pinned: named, paths: elsewhere, line: true, ends: true},
		"on trial":                 {rule: func(r *model.Rule) { r.Status = model.Trial }, pinned: named, paths: elsewhere, line: true},
		"proposed":                 {rule: func(r *model.Rule) { r.Status = model.Proposed }, pinned: named, paths: elsewhere, line: true},
		"should":                   {rule: func(r *model.Rule) { r.Strength = model.Should }, pinned: named, paths: elsewhere, line: true},
		"may":                      {rule: func(r *model.Rule) { r.Strength = model.May }, pinned: named, paths: elsewhere, line: true},
		"a place that exempts":     {place: func(p *model.Place) { p.Exempts = true }, pinned: named, paths: elsewhere},
		"a place of words":         {place: func(p *model.Place) { p.Shape = "words" }, pinned: map[string]any{"views": []any{"nats"}}, paths: elsewhere},
		"takes a file":             {pinned: named, paths: []string{"web/src/views/a.tsx"}},
		"takes a file of others":   {pinned: named, paths: []string{"web/src/screens/a.tsx", "web/src/views/a.json"}},
		"nothing to match":         {pinned: named, paths: []string{"web/a.go"}},
		"not named":                {paths: elsewhere},
		"exempt, sign not read":    {place: exempt, pinned: views("{src,lib}/**"), paths: elsewhere, line: true, ends: true, says: "one pattern for each name"},
		"exempt, a should":         {rule: func(r *model.Rule) { r.Strength = model.Should }, place: exempt, pinned: views("{src,lib}/**"), paths: elsewhere, line: true},
		"exempt, on trial":         {rule: func(r *model.Rule) { r.Status = model.Trial }, place: exempt, pinned: views("{src,lib}/**"), paths: elsewhere, line: true},
		"exempt, nothing to match": {place: exempt, pinned: views("{src,lib}/**"), paths: []string{"web/a.go"}, line: true},
		"exempt, a group of a set": {rule: groupFill, place: exemptSet, pinned: map[string]any{"libs": map[string]any{"mail": []any{"{src,lib}/**"}}}, paths: elsewhere, line: true, ends: true, says: "libs.mail"},
		"a hole of two folders":    {place: holed, pinned: views("cmd/{program}/main.go"), paths: []string{"web/src/a.tsx", "web/cmd/repo/add/main.go"}},
		"a golden of one word":     {place: holed, pinned: views(goldens), paths: []string{"web/src/a.tsx", "web/cmd/add/testdata/help.golden"}},
		"a golden of two words":    {place: holed, pinned: views(goldens), paths: []string{"web/src/a.tsx", "web/cmd/repo/add/testdata/help.golden"}},
		"no golden":                {place: holed, pinned: views(goldens), paths: []string{"web/src/a.tsx", "web/cmd/add/testdata/help.txt"}, line: true, ends: true},
		"a file a run makes":       {place: func(p *model.Place) { p.Shape = "words" }, pinned: views("reports/eslint.json"), paths: elsewhere},
		"a hole with a comma":      {place: holed, pinned: views("src/{a,b}"), paths: []string{"web/src/a.tsx"}, line: true, ends: true, says: "gragas does not read the sign { "},
		"a hole no tool fills":     {pinned: views("src/{x}/**"), paths: []string{"web/src/a/b.tsx"}, line: true, ends: true, says: "gragas does not read the sign { "},
		"a folder in brackets":     {pinned: views("src/app/[id]"), paths: []string{"web/src/app/[id]/page.tsx"}, line: true, ends: true, says: "write a * for the part"},
		"a sign not read":          {pinned: views("src/[ab]*"), paths: []string{"web/src/a.tsx"}, line: true, ends: true, says: "gragas does not read the sign [ "},
	} {
		r, p := rule, place
		if c.rule != nil {
			c.rule(&r)
		}
		if c.place != nil {
			c.place(&p)
		}
		book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{p}}, Rules: []model.Rule{r}}
		got := emptyPlaces(book, c.pinned, []model.RuleID{"a.b.1"}, "web", c.paths, waitingLook{known: true, look: func() markLook { return markLook{paths: c.paths} }})
		ends := model.ProjectCheck{NotChecked: got}.Word() == model.NotReady
		if (len(got) == 1) != c.line || len(got) > 1 || ends != c.ends {
			t.Errorf("%s: ends %v, rows %+v", name, ends, got)
		}
		if !c.ends {
			continue
		}
		wanted := []string{"a.b.1", "skip"}
		if !p.Exempts {
			wanted = append(wanted, "views", "mend the pattern", "until the file is there")
		}
		if c.says != "" {
			wanted = append(wanted, c.says)
		}
		for _, says := range wanted {
			if len(got) == 1 && !strings.Contains(got[0].Msg, says) {
				t.Errorf("%s: %q does not say %q", name, got[0].Msg, says)
			}
		}
	}
}

// manifestsRead is the dependencies of package.json alone: swr.
type manifestsRead struct{}

func (manifestsRead) Read(_ model.Root, file string) ([]model.Dependency, error) {
	if path.Base(file) != "package.json" {
		return nil, nil
	}
	return []model.Dependency{{Name: "swr"}}, nil
}

func (manifestsRead) Module(model.Root, string) (string, error) { return "", nil }

func (manifestsRead) Requires(string, []byte) (model.DependencyManifest, bool, error) {
	return model.DependencyManifest{}, false, nil
}

// TestAManifestAToolNamesIsStillLookedIn: a manifest that a tool's config is
// kept in is no file of a rule, and its dependencies are read all the same.
//
// Risk: a mark by a dependency is never seen, and a waiting rule turns green.
func TestAManifestAToolNamesIsStillLookedIn(t *testing.T) {
	t.Parallel()
	all := []string{"package.json", "src/a.ts"}
	about := aboutFiles(all, "", nil, []audit.Source{{Files: []string{"package.json"}}})
	got := lookAt(manifestsRead{}, "", project.Nested{}, about, all)
	if !slices.Equal(got.paths, []string{"src/a.ts"}) || len(got.deps) != 1 || got.deps[0].Name != "swr" {
		t.Errorf("paths %q, dependencies %+v", got.paths, got.deps)
	}
}
