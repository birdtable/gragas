package coreapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// linesOf are the lines of p's one section titled so, by the title's start.
func linesOf(t *testing.T, p model.Plan, title string) []string {
	t.Helper()
	for _, s := range p.Sections {
		if strings.HasPrefix(s.Title, title) {
			return s.Lines
		}
	}
	t.Fatalf("no section %q among %q", title, titles(p))
	return nil
}

// oneInEach is one finding of std.errors.1 in each of n files.
func oneInEach(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("std.errors.1 pkg/a%04d.go 1", i)
	}
	return out
}

// TestAReportOfSixteenMiBIsReadAndOneByteMoreRefused.
// Planted failure: a report read whole whatever its size.
// boundary: maxReport
func TestAReportOfSixteenMiBIsReadAndOneByteMoreRefused(t *testing.T) {
	t.Parallel()
	const finding = "std.errors.1 pkg/a.go 1"
	for size, read := range map[int]bool{16 << 20: true, 16<<20 + 1: false} {
		c := countedProject(t)
		// report ends the line, which is the last byte
		ch, r := c.baseline(t, c.report([]string{finding + strings.Repeat(" ", size-len(finding)-1)}))
		if read && (ch == nil || r != nil) {
			t.Errorf("%d bytes: change %t, refusal %v; want it read", size, ch != nil, r)
		}
		if !read && (ch != nil || r == nil || !strings.Contains(r.Observed(), "is past 16777216 bytes")) {
			t.Errorf("%d bytes: change %t, refusal %v; want it refused by its size", size, ch != nil, r)
		}
	}
}

// TestFiveHundredRowsAreShownAndTheRestCounted: in the plan and in a check.
// Planted failure: a list with no end on the screen, or one cut in silence.
// boundary: maxShownRows
func TestFiveHundredRowsAreShownAndTheRestCounted(t *testing.T) {
	t.Parallel()
	for rows, last := range map[int][2]string{
		500: {"std.errors.1  pkg/a0499.go  1", "std.errors.1 in pkg/a0499.go: 0 recorded, 1 now"},
		501: {"and 1 more lines", "and 1 more"},
	} {
		c := countedProject(t)
		c.record(t, c.report(nil))
		req := c.report(oneInEach(rows))
		checked, _ := c.check(t, req)
		req.NewRules = true
		ch, r := c.baseline(t, req)
		if r != nil {
			t.Fatalf("refused: %s", r.Observed())
		}
		for i, got := range [][]string{linesOf(t, planOf(t, ch), "the other findings"), linesOf(t, checked, "more findings than recorded")} {
			if len(got) != rows || got[len(got)-1] != last[i] {
				t.Errorf("%d rows: %d lines, the last %q; want %d, the last %q", rows, len(got), got[len(got)-1], rows, last[i])
			}
		}
	}
}

// TestFiftyNamesNoRuleStatesAreShownAndTheRestCounted.
// Planted failure: every name of a tool with no rule on the screen, or the rest
// dropped in silence.
// boundary: maxShownUnknown
func TestFiftyNamesNoRuleStatesAreShownAndTheRestCounted(t *testing.T) {
	t.Parallel()
	for names, last := range map[int]string{50: "own-049", 51: "and 1 more"} {
		c := countedProject(t)
		c.plugin.OnReport = func(plugin.ReportRequest) (plugin.ReportResponse, error) {
			out := plugin.ReportResponse{Counts: []plugin.RuleCount{}}
			for i := range names {
				out.Unknown = append(out.Unknown, fmt.Sprintf("own-%03d", i))
			}
			return out, nil
		}
		ch, r := c.baseline(t, c.report(nil))
		if r != nil {
			t.Fatalf("refused: %s", r.Observed())
		}
		if got := linesOf(t, planOf(t, ch), "not counted"); len(got) != names || got[len(got)-1] != last {
			t.Errorf("%d names: %d lines, the last %q; want %d, the last %q", names, len(got), got[len(got)-1], names, last)
		}
	}
}
