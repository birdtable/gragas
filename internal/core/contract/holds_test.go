package contract

import (
	"bytes"
	"os"
	"path"
	"testing"
)

// TestAHoldsFileOfContract30ReadsWithNoOwnLinesAndNoSuppressions reads a file
// written before the members of 3.1, then the fixture, which holds both.
// Risk: a committed holds file stops reading after an upgrade, or a member of
// 3.1 is lost between the read and the write.
func TestAHoldsFileOfContract30ReadsWithNoOwnLinesAndNoSuppressions(t *testing.T) {
	t.Parallel()
	_, s := world(t, schemaFiles(t))
	old, err := os.ReadFile("../link/testdata/organisation/clean/holds.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(old, []byte(`"contract":"3.0"`)) {
		t.Fatal("the old file is no longer of contract 3.0")
	}
	got, err := ReadHolds(old, s)
	if err != nil || got.OwnUnexplained != 0 || len(got.Suppressed) != 0 {
		t.Errorf("a 3.0 file = %v, own %d, suppressed %v; want it read, with neither", err, got.OwnUnexplained, got.Suppressed)
	}
	want, err := os.ReadFile(path.Join(fixtureDir, "holds.json"))
	if err != nil {
		t.Fatal(err)
	}
	got, err = ReadHolds(want, s)
	if err != nil || got.OwnUnexplained != 1 || len(got.Suppressed) != 1 {
		t.Fatalf("the fixture = %v, own %d, suppressed %v; want one of each", err, got.OwnUnexplained, got.Suppressed)
	}
	if back, err := EncodeHolds(got); err != nil || !bytes.Equal(back, want) {
		t.Errorf("EncodeHolds(ReadHolds(fixture)) = %v\n%s\nwant\n%s", err, back, want)
	}
}
