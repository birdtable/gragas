package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A tool whose packages are given no entry is said, with the project's parts
// where they are why.
func TestAFileWithNoRuleOfItsToolIsSaid(t *testing.T) {
	t.Parallel()
	in := projectBooked{
		book: model.Book{Rules: []model.Rule{{ID: "go.a.1", Status: model.Active,
			Scope:    &model.RuleScope{Kinds: []string{"service"}},
			Bindings: []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k"}}}}},
		units: []unit{{dir: ".", scope: project.Scope{Parts: []string{"base"}}}},
	}
	o := ownSettings{say: asIs}
	for name, c := range map[string]struct {
		tool     string
		packages []plugin.BuildPackage
		parts    []string
		want     []string
	}{
		"the parts have none": {"standin", []plugin.BuildPackage{{}}, []string{"base"},
			[]string{"the file placed for standin holds none of the release's rules for it, since the project's parts (base) have none"}},
		"left out for another reason": {"standin", []plugin.BuildPackage{{}}, []string{"base", "go"},
			[]string{"the file placed for standin holds none of the release's rules for it"}},
		"every rule is for another kind": {"standin", []plugin.BuildPackage{{}}, []string{"go"},
			[]string{"the file placed for standin holds none of the release's rules for it"}},
		"a rule is there":             {"standin", []plugin.BuildPackage{{Entries: []plugin.BuildEntry{{Key: "k"}}}}, []string{"go"}, nil},
		"the release has none for it": {"other", []plugin.BuildPackage{{}}, []string{"base"}, nil},
	} {
		in.units[0].scope = project.Scope{Parts: c.parts, Kinds: []string{"library"}}
		var to toPlace
		o.noteNoRule(c.tool, in, c.packages, &to)
		if !slices.Equal(to.notes, c.want) || !slices.Equal(to.ruleless, c.want) {
			t.Errorf("%s: said %q, and to check %q; want %q", name, to.notes, to.ruleless, c.want)
		}
	}
}
