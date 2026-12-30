package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// glob matches a folder by pathglob, which the cases' globs stay inside.
func glob(g, dir string) bool {
	ok, err := pathglob.Matches(g, dir)
	return err == nil && ok
}

// errors4 is go.errors.4 as rulebook v1.0.0 has it: scoped to cli and daemon,
// exempt for a library.
func errors4() model.Rule {
	return model.Rule{ID: "go.errors.4", Scope: &model.RuleScope{Kinds: []string{"cli", "daemon"}},
		Exemptions: []model.Exemption{{Kinds: []string{"library"}, Reason: "It has no main package."}}}
}

// Planted failures: a rule scoped by kind binds where no kind of it is
// declared; a kind exemption lifts a rule where its kind is not declared, or
// misses where it is; a pin with no kinds drops or holds a rule scoped by
// kind; a path exemption takes the whole package; an exemption
// with no field lifts everything.
//
// The rulebook's checkers/rulebook-checks/test/rules.test.mjs holds a copy of
// the rows on paths: one that changes here changes there.
func TestAppliesReadsTheScopeThenTheExemptions(t *testing.T) {
	t.Parallel()
	scope := func(kinds ...string) project.Scope { return project.Scope{Parts: []string{"go"}, Kinds: kinds} }
	byPath := model.Rule{ID: "go.tests.1", Exemptions: []model.Exemption{{Paths: []string{"tools/*"}, Reason: "Tools are scripts."}}}
	both := model.Rule{ID: "go.tests.2", Exemptions: []model.Exemption{{Kinds: []string{"library"}, Paths: []string{"tools/*"}, Reason: "Both."}}}
	cases := []struct {
		name  string
		rule  model.Rule
		scope project.Scope
		dir   string
		want  project.Verdict
		kind  string // the kinds, joined by a comma
	}{
		{"a cli shares a kind of the scope", errors4(), scope("cli"), "pkg-cli", project.InScope, ""},
		{"any one shared kind holds", errors4(), scope("web-app", "daemon"), "", project.InScope, ""},
		{"no shared kind is out of scope", errors4(), scope("web-app"), "", project.OutOfScope, ""},
		{"a library is lifted by its kind", model.Rule{ID: "go.errors.4", Exemptions: errors4().Exemptions}, scope("library"), "pkg-lib", project.Exempt, "library"},
		{"one declared kind of two is named", errors4(), scope("cli", "library"), "pkg-lib", project.InScope, ""},
		{"an exemption of a kind not declared lifts nothing", model.Rule{ID: "go.errors.4", Scope: errors4().Scope,
			Exemptions: []model.Exemption{{Kinds: []string{"daemon"}, Reason: "wrong kind"}}}, scope("cli", "library"), "pkg-lib", project.InScope, ""},
		{"a scope with no kinds leaves a rule of a kind undecided", errors4(), scope(), "", project.Undecided, ""},
		{"a part not in scope is out", model.Rule{ID: "ts.style.1"}, scope("cli"), "", project.OutOfScope, ""},
		{"a scope's parts must share one", model.Rule{ID: "go.x.1", Scope: &model.RuleScope{Parts: []string{"ts"}}}, scope(), "", project.OutOfScope, ""},
		{"a scope's paths match the folder", model.Rule{ID: "go.x.2", Scope: &model.RuleScope{Paths: []string{"svc/*"}}}, scope(), "svc/api", project.InScope, ""},
		{"a scope's paths that miss the folder are out", model.Rule{ID: "go.x.2", Scope: &model.RuleScope{Paths: []string{"svc/*"}}}, scope(), "lib", project.OutOfScope, ""},
		{"a path exemption matches the folder", byPath, scope(), "tools/gen", project.Exempt, ""},
		{"a path exemption that misses the folder lifts nothing", byPath, scope(), "cmd/gen", project.InScope, ""},
		{"an exemption holds when each field it gives holds", both, scope("library"), "tools/gen", project.Exempt, ""},
		{"one field of two holding lifts nothing", both, scope("library"), "cmd/gen", project.InScope, ""},
		{"an exemption with no field lifts nothing", model.Rule{ID: "go.x.3", Exemptions: []model.Exemption{{Reason: "none"}}}, scope("cli"), "", project.InScope, ""},
	}
	for _, c := range cases {
		got := c.scope.Applies(c.rule)
		if c.dir != "" {
			got.Verdict = got.File(c.dir+"/x.go", glob)
		}
		if got.Verdict != c.want || strings.Join(got.Kinds, ",") != c.kind {
			t.Errorf("%s: got %+v, want verdict %d kind %q", c.name, got, c.want, c.kind)
		}
		if c.want == project.Exempt && got.By.Reason == "" && len(got.Except) == 0 {
			t.Errorf("%s: an exemption with no reason: %+v", c.name, got)
		}
	}
}

// TestAnExemptionByKindLiftsOnlyWhereEveryDeclaredKindIsCovered: a folder of
// two kinds keeps a rule that one of them needs. A kind is covered by itself or
// by a kind it implies, and an implied kind is never taken for a declared one.
func TestAnExemptionByKindLiftsOnlyWhereEveryDeclaredKindIsCovered(t *testing.T) {
	t.Parallel()
	imp := project.Implications{"kind:daemon": {"kind:service"}, "mark:quiet": {"kind:daemon"}}
	rule := func(paths []string, kinds ...string) model.Rule {
		return model.Rule{ID: "go.x.1", Exemptions: []model.Exemption{{Kinds: kinds, Paths: paths, Reason: "r"}}}
	}
	tools := []string{"tools/*"}
	cases := []struct {
		name     string
		rule     model.Rule
		declared []string
		want     project.Verdict
		kinds    string
	}{
		{"two kinds, one named", rule(nil, "cli"), []string{"kind:cli", "kind:web-app"}, project.InScope, ""},
		{"two kinds, the other named", rule(nil, "web-app"), []string{"kind:cli", "kind:web-app"}, project.InScope, ""},
		{"two kinds, both named", rule(nil, "cli", "web-app"), []string{"kind:cli", "kind:web-app"}, project.Exempt, "cli,web-app"},
		{"by paths, one named", rule(tools, "cli"), []string{"kind:cli", "kind:web-app"}, project.InScope, ""},
		{"by paths, both named", rule(tools, "cli", "web-app"), []string{"kind:cli", "kind:web-app"}, project.Exempt, ""},
		{"a kind that implies another, itself named", rule(nil, "daemon"), []string{"kind:daemon"}, project.Exempt, "daemon"},
		{"a kind that implies another, the implied one named", rule(nil, "service"), []string{"kind:daemon"}, project.Exempt, "daemon"},
		{"an implied kind covers only the one that implies it", rule(nil, "service"), []string{"kind:daemon", "kind:cli"}, project.InScope, ""},
		{"a kind declared and implied stays declared", rule(nil, "daemon"), []string{"kind:daemon", "kind:service"}, project.InScope, ""},
		{"kinds that only a tag implies", rule(nil, "daemon"), []string{"mark:quiet"}, project.Exempt, "daemon"},
		{"no kind declared", rule(nil, "cli"), nil, project.Undecided, ""},
	}
	for _, c := range cases {
		// implied once, and twice: the second time takes no implied kind for a declared one
		once := project.ScopeFrom(append([]string{"part:go"}, c.declared...)).Implying(imp)
		for _, scope := range []project.Scope{once, once.Implying(imp)} {
			got := scope.Applies(c.rule)
			if got.Verdict == project.InScope {
				got.Verdict = got.File("tools/x.go", glob)
			}
			if got.Verdict != c.want || strings.Join(got.Kinds, ",") != c.kinds {
				t.Errorf("%s: got %+v, want verdict %d kinds %q", c.name, got, c.want, c.kinds)
			}
		}
	}
}
