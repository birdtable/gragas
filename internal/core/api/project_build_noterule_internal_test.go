package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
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
		if !slices.Equal(to.notes, c.want) || !slices.Equal(linesOf(to.lacking), c.want) {
			t.Errorf("%s: said %q, and to check %q; want %q", name, to.notes, linesOf(to.lacking), c.want)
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
		if !slices.Equal(to.notes, c.want) || !slices.Equal(linesOf(to.lacking), c.want) {
			t.Errorf("%s: said %q, and to check %q; want %q", name, to.notes, linesOf(to.lacking), c.want)
		}
	}
}

// A rule none of whose served bindings ships is said to wait on an open entry
// conflict where any one of them is in it, and not the first alone.
func TestARuleWithABindingInAConflictIsSaidSo(t *testing.T) {
	t.Parallel()
	at := func(key string) model.Binding {
		return model.Binding{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: key}
	}
	r := model.Rule{ID: "base.a.1", Status: model.Active, Bindings: []model.Binding{at("first"), at("second")}}
	out := dropped{chain: model.Chain{
		Tightened: []model.BindingRef{r.Bindings[0].Ref(r.ID)},
		Conflicts: []model.Conflict{{Sides: []model.ConflictSide{{Ref: r.Bindings[1].Ref(r.ID)}}}},
	}}
	in := projectBooked{book: model.Book{Rules: []model.Rule{r}}, units: []unit{{dir: ".", scope: project.Scope{Parts: []string{"base"}}}}}
	var to toPlace
	ownSettings{say: asIs}.noteLeftOut(plugin.Tool{Tool: "standin", Targets: []plugin.Target{plugin.TargetSource}}, in, nil, out, &to)
	want := []string{"the file placed for standin leaves out base.a.1, for an open entry conflict"}
	if !slices.Equal(to.notes, want) {
		t.Errorf("said %q, want %q", to.notes, want)
	}
}

// What a build says it can't do is shown with a byte a terminal would act on
// written out, in each of its words.
func TestAnUnactedNotesWordsAreShown(t *testing.T) {
	t.Parallel()
	var to toPlace
	noteUnacted("standin", plugin.BuildResponse{NotDone: []plugin.NotDone{{Rule: "base.a.1", What: "turn-on\x1b", Why: "no"}}}, &to)
	if len(to.notes) != 1 || strings.Contains(to.notes[0], "\x1b") || !strings.Contains(to.notes[0], " of base.a.1: no") {
		t.Errorf("said %q, want one line with no escape byte", to.notes)
	}
}

// A rule that waits for a place, of a tool whose file is not placed, is not
// said not to apply, and no line speaks of a placed file.
func TestARuleWaitingForAPlaceOfAToolWithNoFile(t *testing.T) {
	t.Parallel()
	r := model.Rule{ID: "base.a.1", Status: model.Active, Bindings: []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k"}}}
	in := projectBooked{book: model.Book{Rules: []model.Rule{r}}, units: []unit{{dir: ".", scope: project.Scope{Parts: []string{"base"}}}}}
	m := plugin.Tool{Tool: "standin", Targets: []plugin.Target{plugin.TargetSource}}
	to := toPlace{off: map[string]bool{"standin": true}}
	o := ownSettings{say: asIs, folder: "app"}
	o.noteNoFile(m, in, nil, &to)
	o.noteLeftOut(m, in, nil, dropped{waits: []link.Unnamed{{Rule: r.ID, Key: "k", Places: []string{"doors"}}}}, &to)
	want := []string{"no file is placed for standin: no rule of it that applies here gives it an entry",
		"standin is not given base.a.1, for a place the project hasn't named (doors): name it in the places of app/.gragas/pin.json"}
	if !slices.Equal(to.notes, want) {
		t.Errorf("said %q, want %q", to.notes, want)
	}
}

// Where the pin leaves out one rule of a tool and another waits for a place,
// the pin is not said to leave out both.
func TestThePinIsNotSaidToLeaveOutARuleThatWaits(t *testing.T) {
	t.Parallel()
	bound := []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k"}}
	a := model.Rule{ID: "base.a.1", Status: model.Active, Bindings: bound}
	b := model.Rule{ID: "base.b.1", Status: model.Active, Bindings: bound}
	in := projectBooked{book: model.Book{Rules: []model.Rule{a, b}}, units: []unit{{dir: ".", scope: project.Scope{Parts: []string{"base"}}}}}
	m := plugin.Tool{Tool: "standin", Targets: []plugin.Target{plugin.TargetSource}}
	// base.a.1 has an entry, and the pin leaves it out of the file
	packages := []plugin.BuildPackage{{Entries: []plugin.BuildEntry{{}}}}
	to := toPlace{off: map[string]bool{"standin": true}}
	o := ownSettings{say: asIs, folder: "app"}
	o.noteNoFile(m, in, packages, &to)
	o.noteLeftOut(m, in, nil, dropped{waits: []link.Unnamed{{Rule: b.ID, Key: "k", Places: []string{"doors"}}}}, &to)
	want := []string{"no file is placed for standin: the pin leaves out every rule of it that is given an entry here",
		"standin is not given base.b.1, for a place the project hasn't named (doors): name it in the places of app/.gragas/pin.json"}
	if !slices.Equal(to.notes, want) {
		t.Errorf("said %q, want %q", to.notes, want)
	}
}
