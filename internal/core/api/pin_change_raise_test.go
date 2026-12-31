package coreapi_test

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARaisedRuleWithAChangeIsBuiltWithTheChangedValue: a new rule that waits
// keeps waiting, at report, beside a line of change for it, and raise puts it in
// force with the line's value.
// Planted failure: the line takes it out of waiting, or raise builds it with the
// release's value.
func TestARaisedRuleWithAChangeIsBuiltWithTheChangedValue(t *testing.T) {
	t.Parallel()
	u, to := upgradeThatWaits(t)
	built := &[]plugin.BuildRequest{}
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		p := joins(w, rootOf(t, w))
		answer := p.OnBuild
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			*built = append(*built, in)
			return answer(in)
		}
		approvesShipped(w, to)
	}
	w := upWorld(t, u)
	if done := planned(t, w, u).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
	}
	files := upFiles(w)
	files[".git"] = "gitdir: elsewhere\n"
	files[pinFile] = strings.Replace(files[pinFile], `"tags":`,
		`"change": [{"rule": "std.errors.2", "value": 5, "reason": "r"}], "tags":`, 1)
	maps.DeleteFunc(files, func(_, text string) bool { return text == "" })
	w.Seed(upRepo, files)

	want := plugin.RuleChange{Rule: "std.errors.2", Key: "max-std.errors.2", Target: plugin.Target("source"), Value: canon.Int(5), Folders: []string{}}
	raising := func(rule string) []plugin.BuildRequest {
		*built = nil
		ch, refused, err := coreapi.Raise(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas raise " + rule, Applies: "gragas raise " + rule + " --apply", Who: testWho, Run: "run-" + rule[len(rule)-1:]},
			coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)}, rule)
		if refused != nil || err != nil {
			t.Fatalf("raise %s: %+v, %v", rule, refused, err)
		}
		if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
			t.Fatalf("raise %s ended %+v (%v)", rule, done, done.Refusal)
		}
		return *built
	}
	// each build is handed the line, and says of the waiting rule whether it is at report
	at := func(builds []plugin.BuildRequest, report bool) bool {
		return len(builds) > 0 && !slices.ContainsFunc(builds, func(in plugin.BuildRequest) bool {
			return !slices.ContainsFunc(in.Changed, func(c plugin.RuleChange) bool { return reflect.DeepEqual(c, want) }) ||
				slices.ContainsFunc(in.Level, func(l plugin.RuleLevel) bool { return l.Rule == "std.errors.2" && l.Level == plugin.LevelWordReport }) != report
		})
	}
	if before := raising("std.errors.1"); !at(before, true) {
		t.Errorf("while the rule waits it is not built at report with the line's value: %+v", before)
	}
	if after := raising("std.errors.2"); !at(after, false) {
		t.Errorf("raised, it is not built in force with the line's value: %+v", after)
	}
}
