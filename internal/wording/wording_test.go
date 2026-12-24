package wording_test

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // the table's zones, the same on every system

	"github.com/birdtable/gragas/internal/wording"
)

// said is the input of one case of the table, said by f.
func said(t *testing.T, f wording.Formatter, kind, zone string, input json.RawMessage) string {
	t.Helper()
	read := func(into any) {
		if err := json.Unmarshal(input, into); err != nil {
			t.Fatalf("%s %s: %v", kind, input, err)
		}
	}
	at := func(text string) time.Time {
		when, err := time.Parse(time.RFC3339, text)
		if err != nil {
			t.Fatal(err)
		}
		if zone == "" {
			zone = "UTC"
		}
		in, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		return when.In(in)
	}
	var out string
	var err error
	switch kind {
	case "number":
		var v float64
		read(&v)
		out = f.Number(v)
	case "size":
		var v int64
		read(&v)
		out, err = f.Size(v)
	case "duration":
		var ms int64
		read(&ms)
		out, err = f.Duration(time.Duration(ms) * time.Millisecond)
	case "relative":
		var v struct{ At, Now string }
		read(&v)
		out = f.Relative(at(v.At), at(v.Now))
	case "date", "datetime":
		var v string
		read(&v)
		if kind == "date" {
			return f.Date(at(v))
		}
		out = f.DateTime(at(v))
	case "list":
		var v []string
		read(&v)
		out = f.List(v)
	default:
		t.Fatalf("the table has a kind this formatter has not: %s", kind)
	}
	if err != nil {
		t.Fatalf("%s %s: %v", kind, input, err)
	}
	return out
}

// TestTheGoldenTableOfTheExplorerIsSaidTheSame: every case of the explorer's
// table, read from the one file, is said as it says it.
// Risk: a page written by the engine and the explorer saying one value two ways.
func TestTheGoldenTableOfTheExplorerIsSaidTheSame(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../explorer/contract/testdata/formats.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []struct {
			Kind, Locale, Zone, Expected string
			Input                        json.RawMessage
		}
	}
	if err := json.Unmarshal(data, &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Cases) < 50 {
		t.Fatalf("the table holds %d cases, so it is not the table", len(table.Cases))
	}
	for _, c := range table.Cases {
		if got := said(t, wording.Formatter{Locale: c.Locale}, c.Kind, c.Zone, c.Input); got != c.Expected {
			t.Errorf("%s %s %s: %q, want %q", c.Kind, c.Input, c.Locale, got, c.Expected)
		}
	}
}

// TestValuesBesideTheTable: what the table does not hold and the explorer's
// formatter settles by its runtime.
// Risk: a half rounded down, a carry lost, or a value below zero said.
func TestValuesBesideTheTable(t *testing.T) {
	t.Parallel()
	var f wording.Formatter
	for v, want := range map[float64]string{1.005: "1.01", 999.999: "1,000", -0.5: "-0.5", 12345678.9: "12,345,678.9"} {
		if got := f.Number(v); got != want {
			t.Errorf("Number(%v) = %q, want %q", v, got, want)
		}
	}
	now := time.Date(2026, 11, 16, 16, 0, 0, 0, time.UTC)
	for after, want := range map[time.Duration]string{26 * time.Hour: "tomorrow", -time.Hour: "1 hour ago", time.Minute: "in 1 minute"} {
		if got := f.Relative(now.Add(after), now); got != want {
			t.Errorf("Relative(%v) = %q, want %q", after, got, want)
		}
	}
	_, size := f.Size(-1)
	_, duration := f.Duration(-1)
	if !errors.Is(size, wording.ErrNegative) || !errors.Is(duration, wording.ErrNegative) {
		t.Errorf("below zero: size %v, duration %v, want ErrNegative", size, duration)
	}
}

// TestTheMessageKeysBothSidesShare: the keys the engine says are these, and
// each has the explorer's default words.
// Risk: a word changed in the explorer's catalogue and not in the engine's.
func TestTheMessageKeysBothSidesShare(t *testing.T) {
	t.Parallel()
	const shared = "mark.blocked mark.trial mark.unproven mark.warns " +
		"standing.advisory standing.enforced standing.marked standing.planned standing.proposed " +
		"standing.retired standing.reviewed status.active status.proposed status.retired status.trial"
	words := wording.Words()
	if len(words) != len(strings.Fields(shared)) {
		t.Errorf("the engine holds %d keys, and %d are listed here", len(words), len(strings.Fields(shared)))
	}
	defaults, err := os.ReadFile("../../explorer/packages/core/messages/defaults.ts")
	if err != nil {
		t.Fatal(err)
	}
	for key := range strings.FieldsSeq(shared) {
		if line := `"` + key + `": "` + words[key] + `",`; words[key] == "" || !strings.Contains(string(defaults), line) {
			t.Errorf("the explorer's catalogue has no line %s", line)
		}
	}
}
