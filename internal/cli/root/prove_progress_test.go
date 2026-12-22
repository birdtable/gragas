package root

import (
	"slices"
	"testing"
	"time"

	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestProveSaysItsCountFromTheStartAtATerminalAlone: a terminal is told the
// count as the run begins and at each event; standard error off one is told
// nothing before a case is judged, and that start holds no later line back.
// Risk: a long first case behind a terminal that says nothing, or a log line
// that says no work was done.
func TestProveSaysItsCountFromTheStartAtATerminalAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		width     int
		json      bool
		out, diag []string
	}{
		"at a terminal":  {width: 80, out: []string{"  proving: 0 of 2 cases judged", "  proving: 1 of 2 cases judged"}},
		"off a terminal": {diag: []string{"proving: 1 of 2 cases judged"}},
		"under --json":   {width: 80, json: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.SeedTerminal(porttest.Term{Width: c.width})
			w.Instant(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC))
			diag := &saidLines{}
			s := &session{json: c.json, p: Process{World: w.Ports(), Diagnostics: diag}}
			if told := s.proveProgress(); told != nil {
				told(0, 2)
				told(1, 2)
			}
			if !slices.Equal(w.Said, c.out) || !slices.Equal(diag.said, c.diag) {
				t.Errorf("said %q and, on standard error, %q; want %q and %q", w.Said, diag.said, c.out, c.diag)
			}
		})
	}
}
