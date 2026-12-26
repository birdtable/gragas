package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A tool whose packages are given no entry is said, with the project's parts
// where they are why. A rule at a target the plugin doesn't serve counts toward
// saying it, and not toward the reason.
func TestAFileWithNoRuleOfItsToolIsSaid(t *testing.T) {
	t.Parallel()
	in := projectBooked{
		book: model.Book{Rules: []model.Rule{
			{ID: "go.a.1", Status: model.Active,
				Scope:    &model.RuleScope{Kinds: []string{"service"}},
				Bindings: []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k"}}},
			{ID: "base.b.1", Status: model.Active,
				Bindings: []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetConfig), Key: "c"}}},
		}},
		units: []unit{{dir: ".", scope: project.Scope{Parts: []string{"base"}}}},
	}
	o := ownSettings{say: asIs}
	const plain = "the file placed for standin holds none of the release's rules for it"
	const parts = plain + ", since the project's parts (base) have none"
	source := []plugin.Target{plugin.TargetSource}
	for name, c := range map[string]struct {
		tool     string
		serves   []plugin.Target
		packages []plugin.BuildPackage
		parts    []string
		want     []string
	}{
		// base has a rule for the tool, at a target the plugin doesn't serve
		"the parts have none where it is served": {"standin", source, []plugin.BuildPackage{{}}, []string{"base"}, []string{parts}},
		"every rule is at an unserved target":    {"standin", []plugin.Target{plugin.TargetProse}, []plugin.BuildPackage{{}}, []string{"base"}, []string{plain}},
		"left out for another reason":            {"standin", source, []plugin.BuildPackage{{}}, []string{"base", "go"}, []string{plain}},
		"every rule is for another kind":         {"standin", source, []plugin.BuildPackage{{}}, []string{"go"}, []string{plain}},
		"a rule is there":                        {"standin", source, []plugin.BuildPackage{{Entries: []plugin.BuildEntry{{Key: "k"}}}}, []string{"go"}, nil},
		"the release has none for it":            {"other", source, []plugin.BuildPackage{{}}, []string{"base"}, nil},
	} {
		in.units[0].scope = project.Scope{Parts: c.parts, Kinds: []string{"library"}}
		var to toPlace
		o.noteNoRule(plugin.Tool{Tool: c.tool, Targets: c.serves}, in, c.packages, &to)
		if !slices.Equal(to.notes, c.want) || !slices.Equal(to.lacking, c.want) {
			t.Errorf("%s: said %q, and to check %q; want %q", name, to.notes, to.lacking, c.want)
		}
	}
}

// A rule bound to the tool that waits for a kind the project hasn't named is
// left out of its file, and is named with the way to name one, to init and to
// check alike.
func TestARuleLeftOutForWantOfAKindIsSaid(t *testing.T) {
	t.Parallel()
	bind := []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k"}}
	waits := &model.RuleScope{Kinds: []string{"service"}}
	in := projectBooked{book: model.Book{Rules: []model.Rule{
		{ID: "base.a.1", Status: model.Active, Scope: waits, Bindings: bind},
		{ID: "base.a.2", Status: model.Trial, Scope: waits, Bindings: bind},
		{ID: "base.a.3", Status: model.Active, Bindings: bind},
		// of a part the project doesn't follow, so no kind would bring it in
		{ID: "go.a.1", Status: model.Active, Scope: waits, Bindings: bind},
	}}}
	m := plugin.Tool{Tool: "standin", Targets: []plugin.Target{plugin.TargetSource}}
	const said = "the file placed for standin leaves out base.a.1, base.a.2, for a kind the project hasn't named: " +
		"name the project's kinds in the tags of app/.gragas/pin.json, as kind:<name>"
	for name, c := range map[string]struct {
		kinds []string
		asked []string
		want  []string
	}{
		"no kind is named": {nil, []string{"base.a.3"}, []string{said}},
		"a kind is named":  {[]string{"library"}, []string{"base.a.3"}, nil},
	} {
		in.units = []unit{{dir: ".", scope: project.Scope{Parts: []string{"base"}, Kinds: c.kinds}}}
		packages := []plugin.BuildPackage{{Entries: []plugin.BuildEntry{{Rules: c.asked}}}}
		var to toPlace
		ownSettings{say: asIs, folder: "app"}.noteLeftOut(m, in, packages, dropped{}, &to)
		if !slices.Equal(to.notes, c.want) || !slices.Equal(to.lacking, c.want) {
			t.Errorf("%s: said %q, and to check %q; want %q", name, to.notes, to.lacking, c.want)
		}
	}
}
