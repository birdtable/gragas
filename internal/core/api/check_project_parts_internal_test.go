package coreapi

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAToolOfOtherPartsWithNoConfigIsNotAskedAndItsRulesAreCounted: in a unit
// a tool is not for, its bindings are taken out unless a config of it is
// there, and a rule with no other binding there is counted. A tool the table
// gives no parts stays.
// Planted failures: a TypeScript unit is asked for a Go tool's config, or a
// rule is dropped without a word.
func TestAToolOfOtherPartsWithNoConfigIsNotAskedAndItsRulesAreCounted(t *testing.T) {
	t.Parallel()
	lint := audit.Binding{Rule: "base.errors.1", Tool: "golangci-lint", Key: "errcheck"}
	es := audit.Binding{Rule: "base.errors.1", Tool: "eslint", Key: "no-empty"}
	leak := audit.Binding{Rule: "base.secrets.1", Tool: "gitleaks", Key: "extend.useDefault"}
	ruff := audit.Binding{Rule: "base.style.1", Tool: "ruff", Key: "E501"}
	web := audit.Binding{Rule: "base.errors.1", Tool: "stylelint", Key: "no-empty-source"}
	book := model.Book{
		ToolParts: map[string][]string{"golangci-lint": {"go"}, "eslint": {"ts"}, "ruff": {"py"}, "stylelint": {"web"}},
		Signs:     []model.Sign{{Dimension: "part", Tag: "go", Pattern: "go.mod"}, {Dimension: "part", Tag: "ts", Pattern: "tsconfig.json"}, {Dimension: "part", Tag: "py", Pattern: "pyproject.toml"}},
		Rules:     []model.Rule{{ID: "base.errors.1", Strength: model.Must}, {ID: "base.secrets.1", Strength: model.Must}, {ID: "base.style.1", Strength: model.Must}},
	}
	var sources []audit.Source
	for _, b := range []audit.Binding{lint, es, leak, ruff, web} {
		sources = append(sources, audit.Source{Tool: b.Tool, Kind: audit.KindEntries, Files: []string{b.Tool + ".yml"}})
	}
	for _, c := range []struct {
		name    string
		parts   []string
		bound   []audit.Binding
		there   bool
		files   []string
		unknown bool
		second  []string
		broken  bool
		nested  []string
		inWeb   []audit.Binding
		kept    []audit.Binding
		counted []model.RuleID
	}{
		{name: "another binding is judged", parts: []string{"base", "ts"}, bound: []audit.Binding{lint, es}, kept: []audit.Binding{es}},
		{name: "a config that is there is judged", parts: []string{"base", "ts"}, bound: []audit.Binding{lint}, there: true, kept: []audit.Binding{lint}},
		{name: "no other binding", parts: []string{"base", "ts"}, bound: []audit.Binding{lint}, counted: []model.RuleID{"base.errors.1"}},
		{name: "a tool with no parts", parts: []string{"base", "ts"}, bound: []audit.Binding{leak}, kept: []audit.Binding{leak}},
		{name: "the unit has the part", parts: []string{"base", "go"}, bound: []audit.Binding{lint}, kept: []audit.Binding{lint}},
		{name: "a go.mod the pin does not name", parts: []string{"base", "ts"}, bound: []audit.Binding{lint}, files: []string{"tools/go.mod"}, kept: []audit.Binding{lint}},
		{name: "the files are not listed", parts: []string{"base", "ts"}, bound: []audit.Binding{lint}, unknown: true, kept: []audit.Binding{lint}},
		{name: "a manifest is not read", parts: []string{"base", "ts"}, bound: []audit.Binding{lint}, files: []string{"testdata/package.json"}, broken: true, kept: []audit.Binding{lint}},
		{name: "judged in another unit", parts: []string{"base", "go"}, second: []string{"base", "ts"}, bound: []audit.Binding{lint, es}, kept: []audit.Binding{lint}},
		{name: "a root that holds the part", parts: []string{"base", "go", "ts"}, second: []string{"base", "ts"}, bound: []audit.Binding{lint}, kept: []audit.Binding{lint}},
		{name: "a part the release has no sign for", parts: []string{"base", "ts"}, bound: []audit.Binding{web}, kept: []audit.Binding{web}},
		{name: "a go.mod of a nested project", parts: []string{"base", "ts"}, bound: []audit.Binding{lint}, files: []string{"tools/go.mod"}, nested: []string{"tools"}, counted: []model.RuleID{"base.errors.1"}},
		{name: "a go.mod of a package counts for it alone", parts: []string{"base", "ts"}, second: []string{"base", "ts"}, bound: []audit.Binding{lint}, files: []string{"web/go.mod"}, inWeb: []audit.Binding{lint}},
		{name: "a tool for no unit", parts: []string{"base", "go"}, second: []string{"base", "ts"}, bound: []audit.Binding{lint, es, ruff}, kept: []audit.Binding{lint}, counted: []model.RuleID{"base.style.1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			units := []unit{{}}
			units[0].scope.Parts = c.parts
			sc := scoped{all: c.bound, inUnit: [][]audit.Binding{c.bound}}
			if c.second != nil {
				units = append(units, unit{dir: "web"})
				units[1].scope.Parts = c.second
				sc.inUnit = append(sc.inUnit, c.bound)
			}
			signs := signsOf(book.Signs, "", func() audit.TrackedFiles { return audit.TrackedFiles{Known: !c.unknown, Paths: c.files} },
				units, c.nested, func(string) ([]project.Dependency, error) {
					if c.broken {
						return nil, errors.New("broken")
					}
					return nil, nil
				})
			got, rows := ofOtherParts(book, units, sc, sources, partsLook{
				configured: func(audit.Source, string) bool { return c.there },
				noPlugin:   func(string) bool { return false }, signs: signs,
			})
			if !slices.Equal(got.inUnit[0], c.kept) {
				t.Errorf("kept %v, want %v", got.inUnit[0], c.kept)
			}
			if c.inWeb != nil && !slices.Equal(got.inUnit[1], c.inWeb) {
				t.Errorf("web kept %v, want %v", got.inUnit[1], c.inWeb)
			}
			var counted []model.RuleID
			said := 0
			for _, r := range rows {
				if r.Left == nil {
					said++
					continue
				}
				counted = append(counted, r.Left.MustRules...)
			}
			if (said == 1) != (len(c.files) > len(c.nested) || c.unknown) {
				t.Errorf("%d rows say why a tool was kept: %+v", said, rows)
			}
			if !slices.Equal(counted, c.counted) {
				t.Errorf("counted %v, want %v", counted, c.counted)
			}
		})
	}
}

// TestOnlyALookThatEndedSaysThereIsNoConfig: a config above the unit, in
// another case, a link or a folder in its place counts as there.
// Planted failure: a link to nothing reads as no config, and its rules are no
// longer asked.
func TestOnlyALookThatEndedSaysThereIsNoConfig(t *testing.T) {
	t.Parallel()
	src := audit.Source{Tool: "golangci-lint", Files: []string{".golangci.yml"}}
	for _, c := range []struct {
		name string
		repo fs.FS
		want bool
	}{
		{name: "none", repo: fstest.MapFS{"web/a.ts": &fstest.MapFile{}}},
		{name: "above the unit", repo: fstest.MapFS{".golangci.yml": &fstest.MapFile{}, "web/a.ts": &fstest.MapFile{}}, want: true},
		{name: "in another case", repo: fstest.MapFS{"web/.Golangci.yml": &fstest.MapFile{}}, want: true},
		{name: "a link to nothing", repo: fstest.MapFS{"web/.golangci.yml": &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("gone")}}, want: true},
		{name: "a folder in its place", repo: fstest.MapFS{"web/.golangci.yml/x": &fstest.MapFile{}}, want: true},
		{name: "a folder that cannot be listed", repo: shutTree{}, want: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := configIn(c.repo)(src, "web"); got != c.want {
				t.Errorf("there is a config: %v, want %v", got, c.want)
			}
		})
	}
}

// shutTree is a tree none of whose folders can be listed.
type shutTree struct{}

func (shutTree) Open(string) (fs.File, error) { return nil, fs.ErrPermission }
