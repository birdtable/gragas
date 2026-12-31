package coreapi

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// askedFor is a stand-in that keeps the packages its build was asked for.
type askedFor struct {
	answered
	got *[]plugin.BuildPackage
}

func (askedFor) Manifest() plugin.Tool {
	m := answered{}.Manifest()
	m.Targets, m.Build.Requires = []plugin.Target{plugin.TargetSource}, nil
	return m
}

func (a askedFor) Build(_ context.Context, req plugin.BuildRequest) (plugin.BuildResponse, error) {
	*a.got = req.Packages
	return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "built.json", Text: "{}\n", Role: plugin.RoleBuilt}}}, nil
}

// TestEachFolderGetsTheValueOfTheRuleItFollows: of two rules that set one key
// two ways, for React and for a server, a folder that follows one gets that
// one's value and a folder that follows both gets neither, and both are named.
func TestEachFolderGetsTheValueOfTheRuleItFollows(t *testing.T) {
	t.Parallel()
	rule := func(id string, value int) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Strength: model.Must, Bindings: []model.Binding{
			{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "max", Value: value, Severity: model.SeverityError, Rung: 1}}}
	}
	book := model.Book{Rules: []model.Rule{rule("react.a.1", 1), rule("server.a.1", 2)}}
	in := func(dir string, parts ...string) unit { return unit{dir: dir, scope: project.Scope{Parts: parts}} }
	const clash = "the file placed for standin holds neither value of max "
	const both = ", which react.a.1 and server.a.1 set two ways: neither rule is held there"
	for name, c := range map[string]struct {
		units []unit
		// want is, by package, the value and rules of each entry
		want []string
		said []string
	}{
		"one":                 {[]unit{in(".", "react")}, []string{`: 1 [react.a.1]`}, nil},
		"the other":           {[]unit{in(".", "server")}, []string{`: 2 [server.a.1]`}, nil},
		"both in one folder":  {[]unit{in(".", "react", "server")}, []string{``}, []string{clash + "at the repository's root" + both}},
		"one in each of two":  {[]unit{in("web", "react"), in("api", "server")}, []string{`web: 1 [react.a.1]`, `api: 2 [server.a.1]`}, nil},
		"both in one of two":  {[]unit{in("web", "react", "server"), in("api", "server")}, []string{`web`, `api: 2 [server.a.1]`}, []string{clash + "in web" + both}},
		"both in both of two": {[]unit{in("web", "react", "server"), in("api", "react", "server")}, []string{`web`, `api`}, []string{clash + "in web, api" + both}},
	} {
		w := porttest.NewWorld(t)
		o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
		var got []plugin.BuildPackage
		var to toPlace
		if err := o.buildTool(t.Context(), askedFor{got: &got}, projectBooked{book: book, units: c.units}, &to); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var packages []string
		for _, p := range got {
			line := p.Folder
			for _, e := range p.Entries {
				line += fmt.Sprintf(": %v %v", e.Value, e.Rules)
			}
			packages = append(packages, line)
		}
		if c.want[0] == "" && len(packages) == 1 && packages[0] == "" {
			packages = []string{""}
		}
		if !slices.Equal(packages, c.want) {
			t.Errorf("%s: built %q, want %q", name, packages, c.want)
		}
		var said []string
		for _, l := range to.lacking {
			if l.ends && slices.Equal(l.rules, []model.RuleID{"react.a.1", "server.a.1"}) {
				said = append(said, l.msg)
			}
		}
		if !slices.Equal(said, c.said) {
			t.Errorf("%s: said to check %q, want %q; notes %q", name, said, c.said, to.notes)
		}
	}
}

// TestARuleThatDoesNotApplyStopsNoBuild: its place cannot be filled, and no
// folder follows it.
func TestARuleThatDoesNotApplyStopsNoBuild(t *testing.T) {
	t.Parallel()
	at := func(id string, options map[string]any, fills any) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Bindings: []model.Binding{
			{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: id, Severity: model.SeverityError, Rung: 1,
				Options: options, Fills: fills}}}
	}
	book := model.Book{Rules: []model.Rule{at("server.a.1", nil, nil),
		at("go.a.1", map[string]any{"files": []any{nil}}, map[string]any{"/files": "nowhere"})}}
	w := porttest.NewWorld(t)
	o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
	var got []plugin.BuildPackage
	var to toPlace
	units := []unit{{dir: ".", scope: project.Scope{Parts: []string{"server"}}}}
	if err := o.buildTool(t.Context(), askedFor{got: &got}, projectBooked{book: book, units: units}, &to); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].Entries) != 1 || got[0].Entries[0].Key != "server.a.1" {
		t.Errorf("built %+v, want the server rule's entry", got)
	}
}

// TestAReleaseHoldsNeitherStatementOfAKeyStatedApart: a preset holds one value
// of a key, so it holds neither, and the other entries stay.
func TestAReleaseHoldsNeitherStatementOfAKeyStatedApart(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "react.a.1"}, {ID: "server.a.1"}, {ID: "server.a.2"}}}
	entry := func(key, rule string, value, side int) link.Entry {
		return link.Entry{Side: side, Rules: []model.RuleID{model.RuleID(rule)},
			Binding: model.Binding{Tool: "standin", Key: key, Value: value, Severity: model.SeverityError}}
	}
	entries := []link.Entry{entry("max", "react.a.1", 1, 1), entry("max", "server.a.1", 2, 2), entry("other", "server.a.2", 3, 0)}
	req, asked, err := releaseBuild(book, "standin", answered{}.Manifest(), nil, entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || len(req.Packages[0].Entries) != 1 || req.Packages[0].Entries[0].Key != "other" {
		t.Errorf("a release asks for %+v, want the entry of other alone", req.Packages)
	}
}

// TestATrialRuleTakesNoActiveStatementAway: where a trial rule apart from an
// active one states a key otherwise, the release and a folder that follows both
// hold the active rule's, and a folder that follows the trial alone holds its.
func TestATrialRuleTakesNoActiveStatementAway(t *testing.T) {
	t.Parallel()
	rule := func(id string, status model.Status, value int) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: status, Strength: model.Must, Bindings: []model.Binding{
			{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "max", Value: value, Severity: model.SeverityError, Rung: 1}}}
	}
	book := model.Book{Rules: []model.Rule{rule("react.a.1", model.Trial, 1), rule("server.a.1", model.Active, 2)}}
	two := model.Book{Rules: append([]model.Rule{rule("go.a.1", model.Active, 3)}, book.Rules...)}
	const over = "the file placed for standin leaves out what the trial rule react.a.1 says of max at the repository's root: an active rule sets it another way"
	for name, c := range map[string]struct {
		book  model.Book
		parts []string
		want  []string // the root package's entries
		said  int
		over  []string
	}{
		"the trial alone":           {book, []string{"react"}, []string{"1 [react.a.1]"}, 0, nil},
		"the trial and the active":  {book, []string{"react", "server"}, []string{"2 [server.a.1]"}, 0, []string{over}},
		"a third rule not followed": {two, []string{"react", "server"}, []string{"2 [server.a.1]"}, 0, []string{over}},
		"two active that disagree":  {two, []string{"react", "server", "go"}, nil, 1, []string{over}},
	} {
		w := porttest.NewWorld(t)
		o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
		var got []plugin.BuildPackage
		var to toPlace
		units := []unit{{dir: ".", scope: project.Scope{Parts: c.parts}}}
		if err := o.buildTool(t.Context(), askedFor{got: &got}, projectBooked{book: c.book, units: units}, &to); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var entries []string
		for _, p := range got {
			for _, e := range p.Entries {
				entries = append(entries, fmt.Sprintf("%v %v", e.Value, e.Rules))
			}
		}
		var outvoted []string
		for _, n := range to.notes {
			if strings.Contains(n, "leaves out") {
				outvoted = append(outvoted, n)
			}
		}
		if !slices.Equal(outvoted, c.over) {
			t.Errorf("%s: said of a trial rule %q, want %q", name, outvoted, c.over)
		}
		ends := 0
		for _, l := range to.lacking {
			if l.ends {
				ends++
			}
		}
		if !slices.Equal(entries, c.want) || ends != c.said {
			t.Errorf("%s: built %q with %d clashes, want %q and %d", name, entries, ends, c.want, c.said)
		}
	}
	by, _ := link.Shippable(book, link.ChainOf(book, nil), func(string) bool { return true },
		func(string) ([]model.TargetType, bool) {
			return []model.TargetType{model.TargetType(plugin.TargetSource)}, true
		})
	req, _, err := releaseBuild(book, "standin", answered{}.Manifest(), nil, by["standin"])
	if err != nil {
		t.Fatal(err)
	}
	if es := req.Packages[0].Entries; len(es) != 1 || fmt.Sprint(es[0].Value, es[0].Rules) != "2 [server.a.1]" {
		t.Errorf("a release asks for %+v, want the active rule's entry", es)
	}
}

// TestExplainSaysNoReleaseFileShipsAStatementTheReleaseLeavesOut: of a key
// two rules apart state two ways, the release's file ships neither.
func TestExplainSaysNoReleaseFileShipsAStatementTheReleaseLeavesOut(t *testing.T) {
	t.Parallel()
	rule := func(id string, value int) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Bindings: []model.Binding{
			{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "max", Value: value, Severity: model.SeverityError, Rung: 1}}}
	}
	book := model.Book{Rules: []model.Rule{rule("react.a.1", 1), rule("server.a.1", 2)}}
	if got := shippedBy(book, link.ChainOf(book, nil), map[string]port.Plugin{"standin": askedFor{}}); len(got) != 0 {
		t.Errorf("explain says the release ships %+v, want none", got)
	}
}

// TestCheckDoesNotEndOnZeroForAMustRuleThatAClashLeavesUnheld: the row of the
// clash names the tool and counts the must rules, so the run is not ready.
func TestCheckDoesNotEndOnZeroForAMustRuleThatAClashLeavesUnheld(t *testing.T) {
	t.Parallel()
	to := toPlace{}
	met := []clash{{key: "max", rules: []model.RuleID{"react.a.1", "server.a.1"}, folders: []string{"."}}}
	ownSettings{say: asIs}.noteClashes("standin", met, &to)
	c := placedCheck{rulesOf: func(string) (int, []model.RuleID) { return 2, met[0].rules }}
	for _, line := range to.lacking {
		c.leftOut(line)
	}
	row := model.ProjectCheck{NotChecked: c.out.NotChecked, Unread: c.out.Unread}
	if row.Word() != model.NotReady || !slices.Equal(c.out.Unread, met[0].rules) {
		t.Errorf("the run ends %q with %v not judged, want %q with both rules", row.Word(), c.out.Unread, model.NotReady)
	}
}

// TestCheckDoesNotEndOnZeroForAClashWithNoMustRule: the tool is one its plugin
// does not read, so the clash's row is all that says the key is unheld.
func TestCheckDoesNotEndOnZeroForAClashWithNoMustRule(t *testing.T) {
	t.Parallel()
	to := toPlace{}
	met := []clash{{key: "max", rules: []model.RuleID{"react.a.1", "server.a.1"}, folders: []string{"."}}}
	ownSettings{say: asIs}.noteClashes("standin", met, &to)
	c := placedCheck{rulesOf: func(string) (int, []model.RuleID) { return 0, nil }}
	for _, line := range to.lacking {
		c.leftOut(line)
	}
	row := model.ProjectCheck{NotChecked: c.out.NotChecked, Unread: c.out.Unread}
	if row.Word() != model.NotReady || len(c.out.Unread) != 0 || len(row.NotChecked) != 1 ||
		row.NotChecked[0].Tool != "standin" || row.NotChecked[0].Bindings != 2 {
		t.Errorf("the run ends %q over %+v, want %q over one row of standin and its 2 rules", row.Word(), row.NotChecked, model.NotReady)
	}
}

// TestTheCompareJoinsTheRulesTheBuildJoins: a rule no folder follows, whose
// place cannot be filled, stops the compare no more than it stops the build.
func TestTheCompareJoinsTheRulesTheBuildJoins(t *testing.T) {
	t.Parallel()
	at := func(id string, options map[string]any, fills any) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Bindings: []model.Binding{
			{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: id, Severity: model.SeverityError, Rung: 1,
				Options: options, Fills: fills}}}
	}
	book := model.Book{Rules: []model.Rule{at("server.a.1", nil, nil),
		at("go.a.1", map[string]any{"files": []any{nil}}, map[string]any{"/files": "nowhere"})}}
	w := porttest.NewWorld(t)
	c := placedCheck{read: &pinnedRelease{whole: model.Whole(book)}, from: toPlace{targets: map[string][]plugin.Target{"standin": {plugin.TargetSource}}},
		units: []unit{{dir: ".", scope: project.Scope{Parts: []string{"server"}}}}}
	c.ask.Plugins.Plugins, c.ask.Plugins.Root = noPlugins{}, w.Seed("/proj", nil)
	c.l.Records.Lock = &model.LockRecord{}
	req, _, err := c.compareRequest(t.Context(), "standin", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(req.Packages) != 1 || len(req.Packages[0].Entries) != 1 || req.Packages[0].Entries[0].Key != "server.a.1" {
		t.Errorf("compare is handed %+v, want the server rule's entry", req.Packages)
	}
}

// TestAReleaseKeepsAStatementThatHasAPlace: the active rule's entry has a
// place a release holds without a name, and a trial rule apart from it states
// the key another way. The active statement stays in the release's preset.
//
// Risk: the release leaves an active rule out of its preset and says nothing.
func TestAReleaseKeepsAStatementThatHasAPlace(t *testing.T) {
	t.Parallel()
	rule := func(id string, status model.Status, value int) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: status, Strength: model.Must, Bindings: []model.Binding{
			{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "max", Value: value, Severity: model.SeverityError, Rung: 1,
				Options: map[string]any{"ignore": []any{"a", nil}}, Fills: map[string]any{"/ignore/1": "views"}}}}
	}
	book := model.Book{Rules: []model.Rule{rule("react.a.1", model.Active, 1), rule("server.a.1", model.Trial, 2)}}
	book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Exempts: true, Example: `["v/**"]`}}
	by, notes := link.Shippable(book, link.ChainOf(book, nil), func(string) bool { return true },
		func(string) ([]model.TargetType, bool) {
			return []model.TargetType{model.TargetType(plugin.TargetSource)}, true
		})
	if _, err := unplaced(book, by, notes); err != nil {
		t.Fatal(err)
	}
	req, _, err := releaseBuild(book, "standin", answered{}.Manifest(), nil, by["standin"])
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range req.Packages {
		for _, e := range p.Entries {
			got = append(got, fmt.Sprint(e.Value, e.Rules))
		}
	}
	if !slices.Equal(got, []string{"1 [react.a.1]"}) {
		t.Errorf("a release asks for %q, want the active rule's entry", got)
	}
}
