package contract

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// TestAnUnmeasuredHealthNumberIsWrittenWithItsReasonAndReadBack: the contract
// fixture's numbers with one of them unmeasured are written with its reason
// and no value, never a 0 in its place, and read back so; without the reason
// the bundle is refused. The fixture itself has no such number: its data
// holds an item of every set a number divides by, and its numbers are
// recomputed from that data.
func TestAnUnmeasuredHealthNumberIsWrittenWithItsReasonAndReadBack(t *testing.T) {
	t.Parallel()
	const name, why = "review-currency", "no live rule has a review-by"
	_, s := world(t, schemaFiles(t))
	doc, err := ReadBundle(fixtureBytes(t, "bundle.json"), s)
	if err != nil {
		t.Fatalf("ReadBundle of the fixture: %v", err)
	}
	var numbers []model.BundleNumber
	for _, n := range doc.Health.Numbers {
		row := model.BundleNumber{Name: string(n.Name), Value: n.Value}
		if row.Name == name {
			row = model.BundleNumber{Name: name, Reason: why}
		}
		numbers = append(numbers, row)
	}
	file, err := EncodeHealth(numbers)
	if err != nil {
		t.Fatalf("EncodeHealth: %v", err)
	}
	want, err := os.ReadFile("testdata/health-one-absent.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(file, want) {
		t.Errorf("health.json is\n%s\nwant\n%s", file, want)
	}

	health := healthOf(numbers)
	doc.Health, doc.Release.Health = health, &health
	written, err := Encode(Bundle, doc)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	read, err := ReadBundle(written, s)
	if err != nil {
		t.Fatalf("ReadBundle of what was written: %v", err)
	}
	if read.Release.Health == nil {
		t.Fatal("the release read back carries no health")
	}
	for at, h := range map[string][]byte{"health": healthBytes(t, read.Health.ToCanon()), "release.health": healthBytes(t, read.Release.Health.ToCanon())} {
		if !bytes.Equal(h, file) {
			t.Errorf("%s read back is\n%s\nwant\n%s", at, h, file)
		}
	}

	unsaid := health
	unsaid.Numbers = append(unsaid.Numbers[:0:0], health.Numbers...)
	for i := range unsaid.Numbers {
		unsaid.Numbers[i].Reason = nil
	}
	doc.Health, doc.Release.Health = unsaid, &unsaid
	written, err = Encode(Bundle, doc)
	if err != nil {
		t.Fatalf("Encode without the reason: %v", err)
	}
	var refused *Refused
	if _, err := ReadBundle(written, s); !errors.As(err, &refused) {
		t.Errorf("ReadBundle of a number with no value and no reason = %v, want *Refused", err)
	}
}

// healthBytes is v as health.json is laid out.
func healthBytes(t *testing.T, v canon.Value) []byte {
	t.Helper()
	b, err := canon.Encode(v, canon.Document)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
