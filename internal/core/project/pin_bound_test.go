package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARekeyedPinHoldsToTheReadersBound: a re-key that would lay out a pin
// longer than gragas reads is refused.
//
// Risk: gragas writes a pin it then cannot read. Planted: the re-key answering
// its text without the bound.
func TestARekeyedPinHoldsToTheReadersBound(t *testing.T) {
	t.Parallel()
	const head, tail = `{"skip":[{"rule":"a.b.1","reason":"`, `"}]}`
	was := []byte(head + strings.Repeat("x", 1<<20-len(head)-len(tail)) + tail)
	out, err := project.RekeySkips(was, []project.SkipMove{{At: 0, Skip: model.Skip{Rule: "a.b.1"}, To: "a.b.100"}})
	if out != nil || err == nil || !strings.Contains(err.Error(), "longer than 1048576 bytes") {
		t.Errorf("RekeySkips = %d bytes, %v; want the refusal of the bound", len(out), err)
	}
}

// A change spliced into a pin just under the bound that takes it over is
// refused.
func TestARewrittenPinHoldsToTheReadersBound(t *testing.T) {
	t.Parallel()
	head := `{"format":1,"rulebooks":[{"name":"fixture-parent","source":"https://example.com/book.git","version":"0.9.0"}],"tags":["part:base"],"skip":[{"rule":"std.errors.1","reason":"`
	const tail = `"}]}`
	was := []byte(head + strings.Repeat("x", 1<<20-10-len(head)-len(tail)) + tail)
	p, err := project.ParsePin(nil, "pin.json", was)
	if err != nil {
		t.Fatal(err)
	}
	p.Publishers = []string{"a-publisher-with-a-long-name"}
	if _, err := project.RewritePin(was, p); err == nil || !strings.Contains(err.Error(), "longer than 1048576 bytes") {
		t.Errorf("RewritePin = %v, want refused by the bound", err)
	}
}
