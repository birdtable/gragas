package contract

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// sevenNumbers are the seven health numbers, each 1, with those of without
// absent for the reason it gives.
func sevenNumbers(without map[string]string) []model.BundleNumber {
	var out []model.BundleNumber
	for _, name := range model.HealthNames() {
		n := model.BundleNumber{Name: name, Reason: without[name]}
		if n.Reason == "" {
			one := 1.0
			n.Value = &one
		}
		out = append(out, n)
	}
	return out
}

// TestEachHealthSetHoldsItsOwnReasons (S54): an overlay's two sets are told
// apart by what the file says of itself, and a number is absent in each only for
// a reason that set can have. Risk: the numbers of the chain are read as the
// overlay's own, or the overlay's own set hides its history as the parent's.
func TestEachHealthSetHoldsItsOwnReasons(t *testing.T) {
	t.Parallel()
	noHistory := map[string]string{model.HealthCompleteness: model.HealthNoHistory, model.HealthAttentionSize: model.HealthNoHistory, model.HealthDaysToActive: model.HealthNoHistory}
	for name, c := range map[string]struct {
		encode  func([]model.BundleNumber) ([]byte, error)
		without map[string]string
		marked  bool
		says    string
	}{
		"the overlay's own":                       {EncodeHealth, nil, false, ""},
		"the chain's":                             {EncodeResolvedHealth, noHistory, true, ""},
		"the chain's, with stale proof":           {EncodeResolvedHealth, map[string]string{model.HealthProofPassRate: model.HealthStaleProof}, true, ""},
		"the overlay's own, for want of history":  {EncodeHealth, noHistory, false, "whose reason"},
		"the chain's, with no active rule judged": {EncodeResolvedHealth, map[string]string{model.HealthCompleteness: model.HealthNoActiveRule}, true, "whose reason"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := c.encode(sevenNumbers(c.without))
			if c.says != "" {
				if err == nil || !strings.Contains(err.Error(), c.says) {
					t.Fatalf("encoded as %s, %v; want a refusal that says %q", got, err, c.says)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if marked := strings.Contains(string(got), `"resolved": true`); marked != c.marked {
				t.Errorf("the set says it is the resolved one: %t, want %t:\n%s", marked, c.marked, got)
			}
		})
	}
}

// TestReadHealthReadsAReleasesOwnSetAlone: a parent's health.json is read back
// as it was written, and nothing else is taken for it.
func TestReadHealthReadsAReleasesOwnSetAlone(t *testing.T) {
	t.Parallel()
	numbers := sevenNumbers(map[string]string{model.HealthProofPassRate: model.HealthStaleProof})
	own, err := EncodeHealth(numbers)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ReadHealth(own); err != nil || !reflect.DeepEqual(got, numbers) {
		t.Errorf("read back as %+v, %v; want %+v", got, err, numbers)
	}
	chain, err := EncodeResolvedHealth(numbers)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ data, says string }{
		"the resolved set":           {string(chain), "the resolved chain's"},
		"no JSON":                    {"{", "no JSON document"},
		"another document":           {`{"cells":[]}`, "fail their schema"},
		"a number that lacks":        {strings.Replace(string(own), model.HealthRulesHeld, model.HealthCompleteness, 1), "a second time"},
		"a reason of no such number": {strings.Replace(string(own), model.HealthStaleProof, model.HealthNoActiveRule, 1), "whose reason"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got, err := ReadHealth([]byte(c.data)); err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("read as %+v, %v; want a refusal that says %q", got, err, c.says)
			}
		})
	}
}
