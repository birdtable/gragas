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

// TestANamedPlaceThatTakesInNoFileIsSaid: a place named where the files do not
// lie is quiet at its rule, so check says both counts.
//
// Risk: a wrong pattern holds a must rule nowhere in silence.
func TestANamedPlaceThatTakesInNoFileIsSaid(t *testing.T) {
	t.Parallel()
	bd := model.Binding{Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views"}}
	book := model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths", Example: `["a"]`}}},
		Rules:      []model.Rule{{ID: "a.b.1", Files: []string{"**/*.tsx"}, Bindings: []model.Binding{bd}}},
	}
	for name, c := range map[string]struct {
		pinned map[string]any
		paths  []string
		want   int
	}{
		"named elsewhere":  {pinned: map[string]any{"views": []any{"src/views/**"}}, paths: []string{"web/src/screens/a.tsx"}, want: 1},
		"takes a file":     {pinned: map[string]any{"views": []any{"src/views/**"}}, paths: []string{"web/src/views/a.tsx"}},
		"nothing to match": {pinned: map[string]any{"views": []any{"src/views/**"}}, paths: []string{"web/a.go"}},
		"not named":        {paths: []string{"web/src/screens/a.tsx"}},
	} {
		got := emptyPlaces(book, c.pinned, []model.RuleID{"a.b.1"}, "web", waitingLook{known: true, look: func() markLook { return markLook{paths: c.paths} }})
		if len(got) != c.want || c.want == 1 && got[0].Msg != "views takes in 0 files, and files that match what a.b.1 is about (**/*.tsx): 1" {
			t.Errorf("%s: %+v", name, got)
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
