package plugins_test

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFindingsAnswerSaysWhatWasReadExactlyWhereItsManifestSaysItWill holds
// read to the manifest's needs and to the fixtures of the request.
func TestAFindingsAnswerSaysWhatWasReadExactlyWhereItsManifestSaysItWill(t *testing.T) {
	t.Parallel()
	why := "no"
	for _, c := range []struct {
		name  string
		says  bool
		ran   bool
		read  []string
		taken bool
	}{
		{"the feature, the file read", true, true, []string{"a.src"}, true},
		{"the feature, none read", true, true, []string{}, true},
		{"the feature, read absent", true, true, nil, false},
		{"the feature, not run", true, false, nil, true},
		{"the feature, not run with a read", true, false, []string{}, false},
		{"the feature, a path not asked", true, true, []string{"b.src"}, false},
		{"no feature", false, true, nil, true},
		{"no feature, a read", false, true, []string{"a.src"}, false},
		{"no feature, an empty read", false, true, []string{}, false},
	} {
		p := &porttest.StandinPlugin{
			OnPlan: func(plugin.PlanRequest) (plugin.PlanResponse, error) {
				return plugin.PlanResponse{Final: true, Steps: []plugin.Step{}}, nil
			},
			OnFindings: func(plugin.FindingsRequest) (plugin.FindingsResponse, error) {
				out := plugin.FindingsResponse{Ran: c.ran, Read: c.read}
				if !c.ran {
					out.Why = &why
				}
				return out, nil
			},
		}
		if c.says {
			p.Facts.Needs = []string{plugin.FeatureFilesRead}
		}
		_, err := plugins.Findings(t.Context(), open(t, p), &runner{tr: &trace{}}, seed())
		if _, refused := errors.AsType[*plugin.AnswerError](err); refused == c.taken || (err == nil) != c.taken {
			t.Errorf("%s: %v, want taken %t", c.name, err, c.taken)
		}
	}
}
