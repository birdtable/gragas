package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// offRules is twoRulesOneKey with the second rule's binding of another key
// switched off, with its reason.
func offRules() []model.Rule {
	r := twoRulesOneKey(model.SeverityError)
	r[1].Bindings = append(r[1].Bindings, model.Binding{Tool: "lint-a", Target: model.TargetSource, Key: "no-shadow", Severity: model.SeverityOff, Reason: "the compiler holds it"})
	return r
}

// TestAnEntryBoundOffIsSentOffOnlyToAPluginThatNeedsTheFeature: a plugin
// whose manifest needs off-entries is given the entry off, with no severity;
// one that does not is never asked, and the run is refused naming the plugin
// and the feature. Planted failure: the gate dropped asks the plugin, which
// writes the entry on, and the run ends with no error.
// Risk: a plugin that does not know the field writes an entry on that the
// rulebook switches off.
func TestAnEntryBoundOffIsSentOffOnlyToAPluginThatNeedsTheFeature(t *testing.T) {
	t.Parallel()
	got, err := presetCaptured(t, offRules(), func(p *porttest.StandinPlugin) { p.Facts.Needs = []string{plugin.FeatureOffEntries} })
	if err != nil {
		t.Fatal(err)
	}
	var off *plugin.BuildEntry
	for i := range entriesOf(got) {
		if entriesOf(got)[i].Key == "no-shadow" {
			off = &entriesOf(got)[i]
		}
	}
	if off == nil || off.Off == nil || !*off.Off || off.Severity != nil {
		t.Errorf("entries = %+v, want no-shadow off with no severity", entriesOf(got))
	}
	never, err := presetCaptured(t, offRules(), nil)
	if err == nil || !strings.Contains(err.Error(), "standin@1.0.0") || !strings.Contains(err.Error(), plugin.FeatureOffEntries) {
		t.Errorf("a plugin with no off-entries gave %v, want a refusal naming the plugin and the feature", err)
	}
	if never.ToolVersion != "" || len(entriesOf(never)) != 0 {
		t.Errorf("a plugin with no off-entries was asked for its preset: %+v", never)
	}
}
