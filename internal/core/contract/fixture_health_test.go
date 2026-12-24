package contract

import (
	"bytes"
	"os"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAnUnmeasuredHealthNumberIsWrittenWithItsReason: health.json writes a
// number nothing measured as its reason and no value, never a 0 in its place.
func TestAnUnmeasuredHealthNumberIsWrittenWithItsReason(t *testing.T) {
	t.Parallel()
	const name, why = "review-currency", "no live rule has a review-by"
	value := func(v float64) *float64 { return &v }
	numbers := []model.BundleNumber{
		{Name: "rules-held", Value: value(0.8462)},
		{Name: "entries-explained", Value: value(1)},
		{Name: "proof-pass-rate", Value: value(0.75)},
		{Name: "completeness", Value: value(0.2727)},
		{Name: name, Reason: why},
		{Name: "attention-size", Value: value(11)},
		{Name: "days-to-active-median", Value: value(1)},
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

}
