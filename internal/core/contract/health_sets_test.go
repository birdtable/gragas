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

// TestAHealthFileSaysNothingOfASecondSet: a rulebook has one set of numbers, so
// its file has no member that tells two apart, and one that has is refused.
// Risk: the numbers of another set are read as the release's own.
func TestAHealthFileSaysNothingOfASecondSet(t *testing.T) {
	t.Parallel()
	own, err := EncodeHealth(sevenNumbers(nil))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(own), "resolved") {
		t.Errorf("the file speaks of a resolved set:\n%s", own)
	}
	old := strings.Replace(string(own), "{", `{"resolved": false,`, 1)
	if got, err := ReadHealth([]byte(old)); err == nil || !strings.Contains(err.Error(), "resolved") {
		t.Errorf("read as %+v, %v; want a refusal that names resolved", got, err)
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
	for name, c := range map[string]struct{ data, says string }{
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
