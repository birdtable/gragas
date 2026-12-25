package plugins_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

const tableLine = "runner node_modules/{build}/checks/start.x --table {table}"

// TestTheTableNeedsTheLocatedCopy: a run line with {table} runs the package
// below resolve_from that the npm locate reads, and {build} stands nowhere else.
// Planted failure: a line judged by its words alone.
func TestTheTableNeedsTheLocatedCopy(t *testing.T) {
	t.Parallel()
	located := func(line string) plugin.Tool {
		m := extending()
		from := "node_modules"
		m.ResolveFrom = &from
		m.Wiring.RunLine = &line
		return m
	}
	good := located(tableLine)
	if err := plugins.Judge(good); err != nil {
		t.Fatalf("Judge = %v, want nothing against it", err)
	}
	var back plugin.Tool
	if err := back.FromCanon(good.ToCanon()); err != nil {
		t.Fatalf("the generated types refuse it: %v", err)
	}
	for name, line := range map[string]string{
		"no package word":       "runner checks/start.x --table {table}",
		"another folder":        "runner vendor/{build}/start.x --table {table}",
		"a folder above":        "runner ../node_modules/{build}/start.x --table {table}",
		"a second word outside": tableLine + " --from {build}/x",
		"a flag of its own":     "runner {build} --table {table}",
		"no folder after it":    "runner node_modules/{build} --table {table}",
		"climbing after it":     "runner node_modules/{build}/../x --table {table}",
		"no table":              "runner node_modules/{build}/start.x",
	} {
		if r := refusal(t, located(line)); r.Path != "/wiring/run_line" {
			t.Errorf("%s: refused at %s: %s", name, r.Path, r.Why)
		}
	}
	for name, bend := range map[string]func(*plugin.Tool){
		"no locate":       func(m *plugin.Tool) { m.Locate = nil },
		"no resolve_from": func(m *plugin.Tool) { m.ResolveFrom, m.Locate = nil, nil },
	} {
		m := located(tableLine)
		bend(&m)
		if err := plugins.Judge(m); err == nil || !strings.Contains(err.Error(), "locate") {
			t.Errorf("%s: %v, want a refusal that names the locate", name, err)
		}
	}
}

// TestOnlyTheRunLineTakesTheTable: neither word stands in another line, or
// inside a substitution. Planted failure: run_line alone judged.
func TestOnlyTheRunLineTakesTheTable(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		bend func(*plugin.Wiring)
		path string
	}{
		"run_line_all": {func(w *plugin.Wiring) { w.RunLine, w.RunLineAll = new("runner --staged"), new("runner {table}") }, "/wiring/run_line_all"},
		"the baseline": {func(w *plugin.Wiring) { w.Baseline = &plugin.WiringBaseline{Command: new("runner {build}")} }, "/wiring/baseline/command"},
		"in $( )":      {func(w *plugin.Wiring) { w.RunLine = new(tableLine + " $(runner {table})") }, "/wiring/run_line"},
		"beside $( )":  {func(w *plugin.Wiring) { w.RunLine = new(tableLine + " $(runner list)") }, "/wiring/run_line"},
	} {
		m := extending()
		from := "node_modules"
		m.ResolveFrom = &from
		c.bend(m.Wiring)
		if r := refusal(t, m); r.Path != c.path {
			t.Errorf("%s: refused at %s: %s; want %s", name, r.Path, r.Why, c.path)
		}
	}
}
