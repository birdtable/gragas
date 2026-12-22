package porttest_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// standinPlant is one way a stand-in answers otherwise than the standin's
// module, and a line the suite's failure must hold (see passes).
type standinPlant struct {
	label string
	want  string
	plant func(p *porttest.StandinPlugin)
}

// standinPlants are the plants of the suite of cases.
func standinPlants() []standinPlant {
	return []standinPlant{
		{"tool versions served that its manifest does not name", "rank = <nil>, want the plugin's error", func(p *porttest.StandinPlugin) {
			p.Facts.ToolVersions = ">=0.1.0 <3.0.0"
		}},
		{"a plan that reads a config of any name", "plan = <nil>, want the plugin's error", func(p *porttest.StandinPlugin) {
			plan := p.OnPlan
			p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
				r, err := plan(in)
				if ce, ok := errors.AsType[*plugin.CallError](err); ok && ce.Path == "/config/0/path" {
					return plugin.PlanResponse{Steps: []plugin.Step{}, Final: true}, nil
				}
				return r, err
			}
		}},
	}
}

// TestAStandinThatServesMoreThanTheModuleFailsTheSuiteOfCases: the suite is
// red on a stand-in that answers a tool version outside its manifest's range,
// and on one whose plan reads a config the standin does not. The control is
// the stand-in as it is.
func TestAStandinThatServesMoreThanTheModuleFailsTheSuiteOfCases(t *testing.T) {
	t.Parallel()
	suite := func(plant func(p *porttest.StandinPlugin)) func(t *testing.T) {
		return func(t *testing.T) {
			t.Helper()
			contracttest.Plugin(t, func(t *testing.T) port.Plugin {
				t.Helper()
				p := porttest.NewStandinPlugin()
				plant(p)
				return tried(t, p)
			})
		}
	}
	for _, c := range standinPlants() {
		if passes(t, c.label, c.want, suite(c.plant)) {
			t.Errorf("a stand-in with %s passed the suite", c.label)
		}
	}
	if !passes(t, control, "", suite(func(*porttest.StandinPlugin) {})) {
		t.Error("the control, the stand-in as it is, failed the suite")
	}
}

// plantedTrial is a trial whose raw answers go through edit.
type plantedTrial struct {
	port.Trial
	edit func(answer []byte) []byte
}

func (p plantedTrial) Raw(ctx context.Context, request []byte) ([]byte, error) {
	out, err := p.Trial.Raw(ctx, request)
	return p.edit(out), err
}

// swapped is an edit that writes b where an answer has a.
func swapped(a, b string) func([]byte) []byte {
	return func(answer []byte) []byte { return bytes.ReplaceAll(answer, []byte(a), []byte(b)) }
}

// TestATrialThatAnswersOtherwiseFailsTheTrialSuite: the suite is red on a
// trial that tells what it does not serve as a bug, a malformed body as not
// served, or the wrong member, and on one that answers no error. The control
// is the stand-in's trial as it is.
func TestATrialThatAnswersOtherwiseFailsTheTrialSuite(t *testing.T) {
	t.Parallel()
	suite := func(edit func([]byte) []byte) func(t *testing.T) {
		return func(t *testing.T) {
			t.Helper()
			contracttest.Trial(t, func(t *testing.T) port.Trial {
				t.Helper()
				return plantedTrial{Trial: standinTrial(t), edit: edit}
			})
		}
	}
	for _, c := range []struct {
		label, want string
		edit        func([]byte) []byte
	}{
		{"what is not served told as a bug", `plan answered bug at "/for", want unsupported at "/for"`, swapped(`"unsupported"`, `"bug"`)},
		{"a malformed body told as not served", `rank answered unsupported at "", want bug at ""`, swapped(`"bug"`, `"unsupported"`)},
		{"another member named", `plan answered unsupported at "/op", want unsupported at "/for"`, swapped(`"/for"`, `"/op"`)},
		{"an answer that is no error", "want the plugin's error unsupported", func([]byte) []byte { return []byte(`{"ok":{}}`) }},
	} {
		if passes(t, c.label, c.want, suite(c.edit)) {
			t.Errorf("a trial with %s passed the suite", c.label)
		}
	}
	if !passes(t, control, "", suite(bytes.Clone)) {
		t.Error("the control, the stand-in's trial as it is, failed the suite")
	}
}
