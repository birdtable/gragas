package coreapi

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// buildAsked is a stand-in that keeps what its build is asked.
type buildAsked struct {
	answered
	asked *plugin.BuildRequest
}

func (k buildAsked) Build(_ context.Context, req plugin.BuildRequest) (plugin.BuildResponse, error) {
	*k.asked = req
	return plugin.BuildResponse{}, nil
}

// builtWithChange is what a server project's build is asked, where a line of
// change names the rule named, a rule of server.a.1's setting, and waits wait.
func builtWithChange(t *testing.T, named model.RuleID, waits []model.LockWait, levels ...model.PinLevel) plugin.BuildRequest {
	t.Helper()
	rule := func(id model.RuleID) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Bindings: []model.Binding{
			{Tool: "standin", Target: model.TargetSource, Key: "k", Value: 1.0, Severity: model.SeverityError, Rung: 1}}}
	}
	w := porttest.NewWorld(t)
	o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
	in := projectBooked{book: model.Book{Rules: []model.Rule{rule("server.a.1"), rule("go.a.1")}}, waits: waits, levels: levels,
		units:   []unit{{dir: ".", scope: project.Scope{Parts: []string{"server"}}}},
		changes: []project.Changed{{Line: model.PinChange{Rule: string(named), Value: int64(2), Reason: "r"}, Rule: named, Tool: "standin", Key: "k"}}}
	var asked plugin.BuildRequest
	var to toPlace
	if err := o.buildTool(t.Context(), buildAsked{asked: &asked}, in, &to); err != nil {
		t.Fatal(err)
	}
	return asked
}

// handedTwo ends the test unless rows give server.a.1's entry the value 2.
func handedTwo(t *testing.T, rows []plugin.RuleChange) {
	t.Helper()
	if len(rows) != 1 || rows[0].Rule != "server.a.1" || rows[0].Key != "k" || rows[0].Value != canon.Value(canon.Int(2)) {
		t.Errorf("the build is handed %+v, want 2 for the entry of server.a.1", rows)
	}
}

// TestALineReachesAnEntryItsOwnRuleIsNotIn: a line that names a rule of a part
// the project doesn't take gives its value to the entry of a rule that shares
// the setting, which check --list says is changed.
// Planted failure: the entry is looked for by the named rule alone.
func TestALineReachesAnEntryItsOwnRuleIsNotIn(t *testing.T) {
	t.Parallel()
	handedTwo(t, builtWithChange(t, "go.a.1", nil).Changed)
}

// TestARuleThatWaitsIsNotPutInForceByAChange: a changed rule that waits keeps
// waiting, and once raised is built with the changed value.
// Planted failure: the line puts the waiting rule in the build.
func TestARuleThatWaitsIsNotPutInForceByAChange(t *testing.T) {
	t.Parallel()
	waits := []model.LockWait{{Rule: "server.a.1", Tool: "standin", Target: model.TargetSource, Key: "k", Since: "2026-12-01",
		Waiting: model.LockSetting{Severity: model.SeverityError}, Held: &model.LockSetting{Severity: model.SeverityOff}}}
	if rows := builtWithChange(t, "server.a.1", waits).Changed; len(rows) != 0 {
		t.Errorf("a waiting rule is handed %+v", rows)
	}
	handedTwo(t, builtWithChange(t, "server.a.1", nil).Changed)
}

// TestALevelStillSaysHowLoudAChangedRuleIs: the build is handed a changed
// rule at the level of the pin's line, and its entry with the changed value.
// Planted failure: a changed rule loses the level of the pin's line.
func TestALevelStillSaysHowLoudAChangedRuleIs(t *testing.T) {
	t.Parallel()
	asked := builtWithChange(t, "server.a.1", nil, model.PinLevel{For: "rule:server.a.1", Is: model.LoudWarn})
	handedTwo(t, asked.Changed)
	if len(asked.Level) != 1 || asked.Level[0].Rule != "server.a.1" || asked.Level[0].Level != plugin.LevelWordWarn {
		t.Errorf("the build is handed the levels %+v, want server.a.1 at warn", asked.Level)
	}
}

func (k buildAsked) Manifest() plugin.Tool {
	m := k.answered.Manifest()
	m.Targets, m.Build.Requires = []plugin.Target{plugin.TargetSource}, nil
	return m
}
