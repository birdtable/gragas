package plugin

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestARefusalListIsTakenOnlyFromAPluginThatWasToldTheFeature.
func TestARefusalListIsTakenOnlyFromAPluginThatWasToldTheFeature(t *testing.T) {
	t.Parallel()
	sent := &plugin.CallError{Code: plugin.CodeRefused, Message: "m", Refusals: []plugin.Refusal{{Message: "m"}}}
	for name, features := range map[string][]string{"told": {plugin.FeatureRefusalList}, "not told": {}} {
		r := newRigOf(t, manifestOf(t, echo().bytes()), echo().bytes(), features)
		r.codec.refused = sent
		p, err := r.open(t)
		if err != nil {
			t.Fatal(err)
		}
		_, err = p.Preset(t.Context(), plugin.PresetRequest{})
		_, broken := errors.AsType[*plugin.AnswerError](err)
		if _, kept := errors.AsType[*plugin.CallError](err); kept == (name == "not told") || broken != (name == "not told") {
			t.Errorf("%s: %T %v", name, err, err)
		}
	}
}
