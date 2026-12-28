package contract

import (
	"bytes"
	"os"
	"path"
	"testing"
)

// TestTheHoldsFixtureReadsAndWritesAsItWas: the fixture holds both members of
// 3.1, and null in either is read and written back as null. Risk: a member is
// lost between the read and the write, or "not counted" turns into none.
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
	got.OwnUnexplained, got.Suppressed = nil, nil
	null, err := EncodeHolds(got)
	if err != nil || !bytes.Contains(null, []byte(`"own_unexplained": null`)) || !bytes.Contains(null, []byte(`"suppressed": null`)) {
		t.Fatalf("not counted = %v\n%s\nwant both members null", err, null)
	}
	back, err := ReadHolds(null, s)
	if err != nil || back.OwnUnexplained != nil || back.Suppressed != nil {
		t.Errorf("read back = %v, own %v, suppressed %v; want neither counted", err, back.OwnUnexplained, back.Suppressed)
	}
}

// TestTheHoldsFixtureKeepsWhatIsLeftOut reads the rows of the fixture.
// Risk: a row is lost between the read and the write.
func TestTheHoldsFixtureKeepsWhatIsLeftOut(t *testing.T) {
	t.Parallel()
	_, s := world(t, schemaFiles(t))
	want, err := os.ReadFile(path.Join(fixtureDir, "holds.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadHolds(want, s)
	if err != nil || len(got.LeftOut) != 1 {
		t.Fatalf("the fixture = %v, left out %v; want one row", err, got.LeftOut)
	}
}
