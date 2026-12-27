package contract

import (
	"bytes"
	"os"
	"path"
	"testing"
)

// TestTheHoldsFixtureReadsAndWritesAsItWas: the fixture holds both members of
// 3.1. Risk: one of them is lost between the read and the write.
func TestTheHoldsFixtureReadsAndWritesAsItWas(t *testing.T) {
	t.Parallel()
	_, s := world(t, schemaFiles(t))
	want, err := os.ReadFile(path.Join(fixtureDir, "holds.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadHolds(want, s)
	if err != nil || got.OwnUnexplained == nil || *got.OwnUnexplained != 1 || len(got.Suppressed) != 1 {
		t.Fatalf("the fixture = %v, own %v, suppressed %v; want one of each", err, got.OwnUnexplained, got.Suppressed)
	}
	if back, err := EncodeHolds(got); err != nil || !bytes.Equal(back, want) {
		t.Errorf("EncodeHolds(ReadHolds(fixture)) = %v\n%s\nwant\n%s", err, back, want)
	}
}
