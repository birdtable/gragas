package proof_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// TestAListOfModulesAndOfTheContractAreHeldToTheirBounds reads each at its bound and one past it, and weighs cited
// files at theirs. Risk: a list without end, or files without end, are held and judged.
//
// boundary: MaxCitedTotal
// boundary: MaxListBytes
// boundary: maxMany
func TestAListOfModulesAndOfTheContractAreHeldToTheirBounds(t *testing.T) {
	t.Parallel()
	_, err := proof.ReadModuleList("l", []byte(strings.Repeat("a", proof.MaxListBytes)))
	held(t, "a list of 1 MiB", err, "")
	_, err = proof.ReadModuleList("l", []byte(strings.Repeat("a", proof.MaxListBytes+1)))
	held(t, "a list over 1 MiB", err, "over 1 MiB")
	keys := func(n int) []byte {
		labels := make([]string, n)
		for i := range labels {
			labels[i] = `"k` + strconv.Itoa(i) + `"`
		}
		file := recordOf(1, `{"item":"identity","keys":[`+strings.Join(labels, ",")+`]}`)
		return []byte(strings.Replace(file, `"kind":"gate"`, `"kind":"test"`, 1))
	}
	_, err = proof.ReadRecord("r", keys(1000))
	held(t, "1000 keys", err, "")
	_, err = proof.ReadRecord("r", keys(1001))
	held(t, "1001 keys", err, "line 2: keys: more than 1000")
	if proof.CitedTooLarge(proof.MaxCitedTotal) || !proof.CitedTooLarge(proof.MaxCitedTotal+1) {
		t.Error("cited files are not weighed at their bound")
	}
}
