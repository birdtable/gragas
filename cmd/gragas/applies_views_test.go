package main

import (
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/scaletest"
)

// appliesRule is a rule as check reads it, and the kinds its scope excludes,
// which the tables can say and check's reader refuses.
type appliesRule struct {
	name     string
	rule     model.Rule
	excluded []string
}

// appliesPackage is a folder that declares parts and kinds.
type appliesPackage struct {
	path         string
	parts, kinds []string
}

// folderOf is a package's folder as check names it, the root's being empty.
func folderOf(p appliesPackage) string { return strings.TrimPrefix(p.path, ".") }

// appliesTo is what check says of the rule for the file in the package: the
// scope judged over the file, as the view of files judges it, and each
// exemption over the package's folder.
func appliesTo(r model.Rule, p appliesPackage, file string) bool {
	s := project.Scope{Parts: p.parts, Kinds: p.kinds}
	scoped, lifted := r, r
	scoped.Exemptions, lifted.Scope = nil, nil
	return s.Applies(scoped, file, project.PathGlob).Verdict == project.InScope &&
		s.Applies(lifted, folderOf(p), project.PathGlob).Verdict != project.Exempt
}

// tablesOf is the rules and the packages as the rows of the tables.
type tablesOf struct {
	rows     map[string][]any
	matchers int64
	tags     map[string]int64
	// bare leaves a part and a kind with no matcher: the project declares them.
	bare bool
}

func (t *tablesOf) add(table string, row map[string]any) {
	t.rows[table] = append(t.rows[table], row)
}

// tag adds the tag once, with the matcher that gives it, and answers that
// matcher's number.
func (t *tablesOf) tag(id, dimension, how, said string) int64 {
	if n, ok := t.tags[id]; ok {
		return n
	}
	t.add("tags", map[string]any{"tag_id": id, "dimension_id": dimension, "description": "d"})
	if t.bare && how == "declared" {
		t.tags[id] = 0
		return 0
	}
	t.matchers++
	t.tags[id] = t.matchers
	m := map[string]any{"tag_id": id, "matcher_kind": how, "name": said, "pattern": nil}
	if how == "path" {
		m["name"], m["pattern"] = nil, said
	}
	t.add("tag_matchers", m)
	return t.matchers
}

func (t *tablesOf) part(slug string) int64 {
	return t.tag(slug, "part", "declared", "part:"+slug)
}

func (t *tablesOf) kind(slug string) int64 {
	return t.tag("kind."+slug, "kind", "declared", "kind:"+slug)
}

// glob is the tag of a path glob. Two globs take turns at two dimensions, as a
// rulebook may file its path tags in more than one.
func (t *tablesOf) glob(g string) string {
	id := "path." + strings.NewReplacer("/", ".", "*", "x").Replace(g)
	dimension := []string{"path", "generated"}[int(t.matchers)%2]
	t.tag(id, dimension, "path", g)
	return id
}

// scope adds a scope of the given fields, excluding the given kinds.
func (t *tablesOf) scope(id string, parts, kinds, globs, excluded []string) {
	t.add("scopes", map[string]any{"scope_id": id, "description": "d"})
	var required, out []string
	for _, p := range parts {
		t.part(p)
		required = append(required, p)
	}
	for _, k := range kinds {
		t.kind(k)
		required = append(required, "kind."+k)
	}
	for _, g := range globs {
		required = append(required, t.glob(g))
	}
	for _, k := range excluded {
		t.kind(k)
		out = append(out, "kind."+k)
	}
	for _, tag := range required {
		t.add("scope_tags", map[string]any{"scope_id": id, "tag_id": tag, "is_excluded": false})
	}
	for _, tag := range out {
		t.add("scope_tags", map[string]any{"scope_id": id, "tag_id": tag, "is_excluded": true})
	}
}

func appliesTables(rules []appliesRule, packages []appliesPackage, files []string) map[string][]any {
	return tablesFor(&tablesOf{}, rules, packages, files)
}

func tablesFor(t *tablesOf, rules []appliesRule, packages []appliesPackage, files []string) map[string][]any {
	t.rows, t.tags = map[string][]any{}, map[string]int64{}
	for _, d := range []string{"part", "kind", "path", "generated"} {
		t.add("dimensions", map[string]any{"dimension_id": d, "description": "d", "when_missing": "nothing"})
	}
	globs := []string{}
	for i, r := range rules {
		id := string(r.rule.ID)
		part, _, _ := strings.Cut(id, ".")
		t.part(part)
		t.add("rules", map[string]any{"rule_id": id, "statement": "s", "strength": "must", "status": "active", "origin": "authored"})
		if s := r.rule.Scope; s != nil {
			scope := fmt.Sprintf("s.%d", i)
			t.scope(scope, s.Parts, s.Kinds, s.Paths, r.excluded)
			t.add("rule_scopes", map[string]any{"rule_id": id, "scope_id": scope})
			globs = append(globs, s.Paths...)
		}
		for j, e := range r.rule.Exemptions {
			scope := fmt.Sprintf("x.%d.%d", i, j)
			t.scope(scope, nil, e.Kinds, e.Paths, nil)
			t.add("exemptions", map[string]any{"rule_id": id, "scope_id": scope, "reason": "r"})
			globs = append(globs, e.Paths...)
		}
	}
	type given struct {
		tag     string
		matcher int64
	}
	of := make([][]given, len(packages))
	for i, p := range packages {
		for _, s := range p.parts {
			of[i] = append(of[i], given{s, t.part(s)})
		}
		for _, k := range p.kinds {
			of[i] = append(of[i], given{"kind." + k, t.kind(k)})
		}
		for _, g := range globs {
			if id := t.glob(g); project.PathGlob(g, folderOf(p)) && !slices.ContainsFunc(of[i], func(h given) bool { return h.tag == id }) {
				of[i] = append(of[i], given{id, t.tags[id]})
			}
		}
		t.add("packages", map[string]any{"path": p.path})
		for _, g := range of[i] {
			t.add("package_tags", map[string]any{"package_id": i + 1, "tag_id": g.tag, "matcher_id": g.matcher, "evidence": "e"})
		}
	}
	for _, f := range files {
		t.add("files", map[string]any{"path": f, "package_id": packageFor(packages, f) + 1})
		seen := map[string]bool{}
		for _, g := range globs {
			if id := t.glob(g); !seen[id] && project.PathGlob(g, f) {
				seen[id] = true
				t.add("file_tags", map[string]any{"path": f, "tag_id": id, "matcher_id": t.tags[id], "evidence": f})
			}
		}
	}
	return t.rows
}

// packageFor is the index of the nearest package at or above the file.
func packageFor(packages []appliesPackage, file string) int {
	for d := path.Dir(file); ; d = path.Dir(d) {
		if i := slices.IndexFunc(packages, func(p appliesPackage) bool { return p.path == d }); i >= 0 {
			return i
		}
	}
}

// heldToCheck holds the two views, together, to what check says of every rule
// for every file (appliesTo).
func heldToCheck(t *testing.T, rules []appliesRule, packages []appliesPackage, files []string) {
	t.Helper()
	rowsHeldToCheck(t, appliesTables(rules, packages, files), rules, packages, files)
}

// rowsHeldToCheck is heldToCheck of the rows of a load already made.
func rowsHeldToCheck(t *testing.T, tables map[string][]any, rules []appliesRule, packages []appliesPackage, files []string) {
	t.Helper()
	book, err := scaletest.Of(tables)
	if err != nil {
		t.Fatal(err)
	}
	rb, err := book.Load(t.Context(), shutWorld(t).Store)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	rows, err := scaletest.EveryRuleOfAFile(t.Context(), rb)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, row := range rows.Rows {
		got[fmt.Sprint(row[0], " ", row[1])] = true
	}
	for _, r := range rules {
		for _, f := range files {
			p := packages[packageFor(packages, f)]
			want := appliesTo(r.rule, p, f)
			if slices.ContainsFunc(r.excluded, func(k string) bool { return slices.Contains(p.kinds, k) }) {
				want = false
			}
			if has := got[f+" "+string(r.rule.ID)]; has != want {
				t.Errorf("%s: %s in %s (parts %v, kinds %v): the views say %v, check says %v", r.name, r.rule.ID, f, p.parts, p.kinds, has, want)
			}
		}
	}
}

// TestTheViewsSayWhatCheckSaysOfWhereARuleApplies: file_rules and package_rules
// agree with check on each way a scope and an exemption can be written. Risk: a
// query of the store answers other rules for a file than check judges it by.
func TestTheViewsSayWhatCheckSaysOfWhereARuleApplies(t *testing.T) {
	t.Parallel()
	packages := []appliesPackage{
		{".", []string{"go"}, []string{"tool"}},
		{"lib", []string{"go", "web"}, []string{"library"}},
		{"bare", []string{"go"}, nil},
		{"web", []string{"web"}, []string{"tool", "library"}},
	}
	files := []string{"main.go", "gen/a.go", "other/b.go", "lib/c.go", "lib/gen/d.go", "bare/e.go", "bare/gen/f.go", "web/g.go"}
	rule := func(id string, scope *model.RuleScope, exemptions ...model.Exemption) model.Rule {
		return model.Rule{ID: model.RuleID(id), Scope: scope, Exemptions: exemptions}
	}
	byKind := func(k ...string) model.Exemption { return model.Exemption{Kinds: k} }
	byPath := func(p ...string) model.Exemption { return model.Exemption{Paths: p} }
	for _, c := range []appliesRule{
		{name: "two kinds", rule: rule("go.a.1", &model.RuleScope{Kinds: []string{"tool", "library"}})},
		{name: "two parts", rule: rule("go.a.2", &model.RuleScope{Parts: []string{"go", "web"}})},
		{name: "a kind and a path", rule: rule("go.a.3", &model.RuleScope{Kinds: []string{"tool"}, Paths: []string{"gen/**"}})},
		{name: "path tags of two dimensions", rule: rule("go.a.4", &model.RuleScope{Paths: []string{"gen/**", "other/**"}})},
		{name: "an excluded tag", rule: rule("go.a.5", &model.RuleScope{Parts: []string{"go"}}), excluded: []string{"library"}},
		{name: "no scope", rule: rule("go.a.6", nil)},
		{name: "no scope, own part not there", rule: rule("web.a.1", nil)},
		{name: "own part not there though the scope holds", rule: rule("web.a.2", &model.RuleScope{Kinds: []string{"tool"}})},
		{name: "a folder with no kind, a scope by kind", rule: rule("go.a.7", &model.RuleScope{Kinds: []string{"library"}})},
		{name: "a folder with no kind, an exemption by kind", rule: rule("go.a.8", nil, byKind("tool", "library"))},
		{name: "a scope by kind and an exemption by kind", rule: rule("go.a.9", &model.RuleScope{Kinds: []string{"tool", "library"}}, byKind("library"))},
		{name: "no scope, exempt by path", rule: rule("go.a.10", nil, byPath("gen/**"))},
		{name: "a scope by path, exempt by path", rule: rule("go.a.11", &model.RuleScope{Paths: []string{"lib/**"}}, byPath("lib/gen/**"))},
		{name: "a scope by path, exempt by kind", rule: rule("go.a.12", &model.RuleScope{Paths: []string{"gen/**", "bare/**"}}, byKind("tool"))},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			heldToCheck(t, []appliesRule{c}, packages, files)
		})
	}
}

// TestAnExemptionByPathLiftsByThePackagesFolder: check judges a file by the
// folder of the deepest package that holds it, so an exemption lifts in the
// views only where its glob matches that folder. Risk: a query says a rule does
// not hold for a file that check then reports.
func TestAnExemptionByPathLiftsByThePackagesFolder(t *testing.T) {
	t.Parallel()
	root := appliesPackage{".", []string{"go"}, nil}
	gen := appliesPackage{"gen", []string{"go"}, nil}
	for _, c := range []struct {
		name, glob string
		scope      *model.RuleScope
		packages   []appliesPackage
	}{
		{"a glob of files lifts in neither", "**/*.gen.ts", nil, []appliesPackage{root, gen}},
		{"a folder that is a package lifts in both", "gen/**", nil, []appliesPackage{root, gen}},
		{"a folder that is no package lifts in neither", "gen/**", nil, []appliesPackage{root}},
		{"a rule scoped by kind, a folder that is a package", "gen/**", &model.RuleScope{Kinds: []string{"tool"}},
			[]appliesPackage{{".", []string{"go"}, []string{"tool"}}, {"gen", []string{"go"}, []string{"tool"}}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := appliesRule{name: c.name, rule: model.Rule{ID: "go.a.1", Scope: c.scope, Exemptions: []model.Exemption{{Paths: []string{c.glob}}}}}
			heldToCheck(t, []appliesRule{r}, c.packages, []string{"main.go", "gen/a.gen.ts"})
		})
	}
}

// TestTheViewsSayWhatCheckSaysOfTheFixtureBooks: the same for every rule of the
// rulebooks the tests keep, in a folder for each part and kind they name.
func TestTheViewsSayWhatCheckSaysOfTheFixtureBooks(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{
		"../../internal/host/assets/fixture/base",
		"../../internal/host/assets/fixture/other",
		"../../internal/journeys/testdata/history/rulebook",
	} {
		t.Run(path.Base(path.Dir(dir))+"/"+path.Base(dir), func(t *testing.T) {
			t.Parallel()
			p := shutWorld(t)
			root, err := p.Tree.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			rep, err := coreapi.LoadBook(t.Context(), p, root)
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Book.Rules) == 0 {
				t.Fatalf("no rules in %s; findings %v", dir, rep.Findings)
			}
			var rules []appliesRule
			parts, kinds := map[string]bool{}, map[string]bool{}
			for _, r := range rep.Book.Rules {
				rules = append(rules, appliesRule{name: dir, rule: r})
				part, _, _ := strings.Cut(string(r.ID), ".")
				parts[part] = true
				if r.Scope != nil {
					for _, k := range r.Scope.Kinds {
						kinds[k] = true
					}
				}
				for _, e := range r.Exemptions {
					for _, k := range e.Kinds {
						kinds[k] = true
					}
				}
			}
			packages := []appliesPackage{{".", slices.Sorted(maps.Keys(parts)), slices.Sorted(maps.Keys(kinds))}}
			files := []string{"main.go"}
			for _, part := range slices.Sorted(maps.Keys(parts)) {
				packages = append(packages, appliesPackage{path: part, parts: []string{part}})
				files = append(files, part+"/a.go")
			}
			heldToCheck(t, rules, packages, files)
		})
	}
}

// shutWorld is world with its store and then its tree closed when t ends. The
// store keeps a rulebook it loaded until then, and the tree holds every folder
// it opened, which Windows then does not remove. Cleanups run backwards, so a
// test calls it after the t.TempDir of its project.
func shutWorld(t *testing.T) port.Ports {
	t.Helper()
	p := world(t, nil, config.Config{})
	t.Cleanup(func() {
		if c, ok := p.Store.(io.Closer); ok {
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		}
		if err := p.Tree.(*hostfs.Tree).Close(); err != nil {
			t.Errorf("close the tree: %v", err)
		}
	})
	return p
}
