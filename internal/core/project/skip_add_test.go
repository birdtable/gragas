package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestASkipIsAddedLastAndReadBack: a skip is added to a pin with none and to
// one with some, and the reader reads back what was written. Risk: a line
// written that the next command refuses, or one that takes another's place.
func TestASkipIsAddedLastAndReadBack(t *testing.T) {
	t.Parallel()
	names := porttest.NewWorld(t).Ports().FileNames
	add := model.Skip{Rule: "go.a.1", In: []string{"a/b"}, Reason: "r", Until: "2027-01-31", Owner: "o"}
	pin := []byte(ownPin)
	for n := 1; n <= 2; n++ {
		var err error
		if pin, err = project.AddSkip(pin, add); err != nil {
			t.Fatal(err)
		}
		got, err := project.ParsePin(names, "pin.json", pin)
		if err != nil || len(got.Skips) != n {
			t.Fatalf("after %d: %+v, %v\n%s", n, got.Skips, err, pin)
		}
		last := got.Skips[n-1]
		if last.Rule != add.Rule || last.Until != add.Until || last.Owner != add.Owner || len(last.In) != 1 {
			t.Errorf("read back %+v, want %+v", last, add)
		}
	}
}
