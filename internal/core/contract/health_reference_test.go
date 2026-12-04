package contract

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheFieldReferenceListsEachHealthDerivation: the page's Health numbers
// section has one row per number, in S29's order, with the derivation the
// engine computes it by. Risk: a derivation changed in the engine and not on
// the page an adopter reads.
func TestTheFieldReferenceListsEachHealthDerivation(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile(referencePage)
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(page), "\n## Health numbers\n")
	if !ok {
		t.Fatal("the field reference has no Health numbers section")
	}
	var rows []string
	for line := range strings.SplitSeq(section, "\n") {
		if strings.HasPrefix(line, "| `") {
			rows = append(rows, line)
		}
	}
	ds := model.HealthDerivations()
	if len(rows) != len(ds) {
		t.Fatalf("the section has %d rows, want %d", len(rows), len(ds))
	}
	for i, d := range ds {
		if want := "| `" + string(d.Name) + "` | " + d.Derivation + " |"; rows[i] != want {
			t.Errorf("row %d is %q, want %q", i, rows[i], want)
		}
	}
	if !strings.HasSuffix(string(page), HealthSection()) {
		t.Error("the page does not end with the section FieldReference writes: run task gen")
	}
}
