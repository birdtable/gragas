package explain

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheLeadSaysAChangedValue: what the pin's change gives a rule is a note.
// Planted failure: the lead says nothing of it.
func TestTheLeadSaysAChangedValue(t *testing.T) {
	t.Parallel()
	got := fmt.Sprintf("%+v", projectLead(model.ProjectExplained{Changes: []string{"go.a.1 changed lint a to 5 in . because r"}}))
	if !strings.Contains(got, "go.a.1 changed lint a to 5 in . because r") {
		t.Errorf("the lead is %s", got)
	}
}
