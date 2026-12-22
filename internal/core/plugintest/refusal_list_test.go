package plugintest_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestARefusalListIsHeldToTheRequestsFeatures: C9 fails a preset that answers
// a list of its refusals to a request that did not say refusal-list, as the
// engine refuses that answer, and passes it where the request said it.
func TestARefusalListIsHeldToTheRequestsFeatures(t *testing.T) {
	t.Parallel()
	const said = "/error/refusals"
	for name, told := range map[string]bool{"told": true, "not told": false} {
		b, e := withPlugin(t), withEngine()
		e.Features = []string{plugin.FeatureRefusalList}
		if told {
			for i, c := range b.Cases {
				b.Cases[i].Request = []byte(strings.Replace(string(c.Request), `"features":[]`, `"features":["refusal-list"]`, 1))
			}
		}
		e.Rules = func(r plugin.Request, _ []byte, _ []string) error {
			if r.Op != plugin.OpPreset {
				return nil
			}
			return &plugin.CallError{Code: plugin.CodeRefused, Message: "no", Refusals: []plugin.Refusal{{Message: "no"}}}
		}
		got := runWith(t, e, resave(b))[9]
		what := strings.Join(got.What, "\n")
		switch {
		case told && got.Status != model.CheckPassed:
			t.Errorf("%s: C9 is %s %s, want passed", name, got.Status, what)
		case !told && (got.Status != model.CheckFailed || !strings.Contains(what, said)):
			t.Errorf("%s: C9 is %s %s, want failed naming %s", name, got.Status, what, said)
		}
	}
}
