package coreapi

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestAToolOfRulesOnTrialAloneGetsItsInstallLine: init places the file of a
// tool whose rules are all on trial, so it names how to install it, and prints
// nothing that runs it. Planted failure: the tools chosen by rules in force
// alone.
func TestAToolOfRulesOnTrialAloneGetsItsInstallLine(t *testing.T) {
	t.Parallel()
	on := func(tool string, status model.Status) model.Rule {
		return model.Rule{ID: model.RuleID("code." + tool + ".1"), Status: status, Bindings: []model.Binding{{Tool: tool, Severity: model.SeverityError}}}
	}
	book := model.Book{Rules: []model.Rule{
		on("both", model.Trial), on("both", model.Active), on("tried", model.Trial), on("unplaced", model.Trial),
	}}
	scopes := []project.Scope{{Parts: []string{"code"}}}
	if got := trialTools(book, scopes); !slices.Equal(got, []string{"tried", "unplaced"}) {
		t.Fatalf("on trial alone: %q", got)
	}
	step := &modelplugin.Wiring{Install: []string{"npm", "install", "tried@1.0.0"}}
	command := "{tool} run"
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	ask := ProjectWiringAsk{Line: line, OnTrial: []string{"tried", "unplaced"}, Released: map[string]modelplugin.Tool{
		"tried":    {Tool: "tried", Place: []string{"config.json"}, Wiring: &modelplugin.Wiring{Install: step.Install, RunLine: &command}},
		"unplaced": {Tool: "unplaced", Wiring: step},
	}}
	var out model.ProjectWiring
	if err := trialLines(ask, wired{}, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Lines) == 0 || len(out.NoHook) != 0 {
		t.Fatalf("lines %+v, without a hook %+v", out.Lines, out.NoHook)
	}
	for _, l := range out.Lines {
		if l.Tool != "tried" || l.Kind == model.WiringRun || l.Kind == model.WiringHook {
			t.Errorf("printed %+v", l)
		}
		if l.Kind == model.WiringInstall && !strings.HasSuffix(l.Where, onTrialSays) {
			t.Errorf("the note %q does not say the rules are on trial", l.Where)
		}
	}
}

// TestNoInstallLineComesOfARefusedRelease: init prints no line of a release it
// refuses, the install line of a tool on trial included.
//
// Risk: a person runs a command taken from a release the same run refused.
func TestNoInstallLineComesOfARefusedRelease(t *testing.T) {
	t.Parallel()
	step := &modelplugin.Wiring{Install: []string{"npm", "install", "tried@1.0.0"}}
	line := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	ask := ProjectWiringAsk{Line: line, OnTrial: []string{"tried"}, Unread: errors.New("refused"), Released: map[string]modelplugin.Tool{
		"tried": {Tool: "tried", Place: []string{"config.json"}, Wiring: step},
	}, bound: []string{"cached-tests"}}
	// nor is what a refused release's rules ask of the push hook said
	if got := ask.OfNoTool().bound; got != nil {
		t.Errorf("still bound %v", got)
	}
	var out model.ProjectWiring
	if err := trialLines(ask.OfNoTool(), wired{}, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Lines) != 0 {
		t.Errorf("printed %+v", out.Lines)
	}
}

// TestAMoveOfThePartsAsksForNoToolOnTrialAgain: after a move of the parts, a
// tool on rules on trial alone gets its install line only where the old parts
// had no rule of it.
//
// Risk: init asks again for a tool the old parts set up, or passes over one
// the new parts bring.
func TestAMoveOfThePartsAsksForNoToolOnTrialAgain(t *testing.T) {
	t.Parallel()
	on := func(part, tool string, status model.Status) model.Rule {
		return model.Rule{ID: model.RuleID(part + "." + tool + ".1"), Status: status, Bindings: []model.Binding{{Tool: tool, Severity: model.SeverityError}}}
	}
	book := model.Book{Rules: []model.Rule{
		on("code", "tried", model.Trial), on("code", "forced", model.Active),
		on("go", "tried", model.Trial), on("go", "forced", model.Trial), on("go", "new", model.Trial),
	}}
	form := ProjectInit{Parts: []string{"code", "go"}}
	if got := form.trialToolsToWire(book); !slices.Equal(got, []string{"new", "tried"}) {
		t.Errorf("with no move: %q", got)
	}
	form.moved = &model.Pin{Tags: []string{"part:code"}}
	if got := form.trialToolsToWire(book); !slices.Equal(got, []string{"new"}) {
		t.Errorf("after the move from code: %q", got)
	}
}
