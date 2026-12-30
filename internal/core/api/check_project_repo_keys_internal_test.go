package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// A key a must rule binds that no check judges is counted as not judged, and
// ends nothing, since nobody in the project can end it. Planted failure: the
// row listed and left out of the count.
func TestAKeyNoCheckJudgesIsCountedAndEndsNothing(t *testing.T) {
	t.Parallel()
	rows := unjudgedKeys(map[string]string{"made-up": "go.errors.1", "other": "go.errors.2"}, true, []string{"made-up"})
	p := model.ProjectCheck{NotChecked: rows}
	if len(rows) != 2 || p.NotJudged() != 1 || p.Word() != model.Done {
		t.Errorf("rows %+v: %d not judged, ends %q", rows, p.NotJudged(), p.Word())
	}
}
