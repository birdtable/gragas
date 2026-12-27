package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestATrialEntryAtWarningIsNotWeaker: a rule on trial is built at its tool's
// warning severity, so check and explain hold its entry to that, unless an
// active rule holds the entry too.
func TestATrialEntryAtWarningIsNotWeaker(t *testing.T) {
	t.Parallel()
	const tool, key = "eslint", "no-var"
	as := func(s plugin.Severity) plugin.Entry { return plugin.Entry{Key: key, On: true, Severity: &s} }
	off := plugin.Entry{Key: key}
	trial, active := []model.Status{model.Trial}, []model.Status{model.Active}
	both := []model.Status{model.Trial, model.Active}
	for _, c := range []struct {
		name   string
		rules  []model.Status
		entry  plugin.Entry
		weaker bool
	}{
		{"on trial at warning", trial, as(plugin.SeverityWarning), false},
		{"on trial, off", trial, off, true},
		{"on trial below warning", trial, as(plugin.SeverityInfo), true},
		{"an active rule holds it too", both, as(plugin.SeverityWarning), true},
		{"active at warning", active, as(plugin.SeverityWarning), true},
		{"on trial at error", trial, as(plugin.SeverityError), false},
	} {
		var book model.Book
		var idx project.Index
		for i, status := range c.rules {
			id := []string{"a", "b"}[i]
			bd := model.Binding{Tool: tool, Target: "typescript", Key: key, Severity: model.SeverityError}
			book.Rules = append(book.Rules, model.Rule{ID: model.RuleID(id), Status: status, Bindings: []model.Binding{bd}})
			idx.Rows = append(idx.Rows, project.IndexRow{ID: id, Standing: string(status)})
			idx.Preset = append(idx.Preset, project.IndexBinding{Rule: id, Tool: tool, Target: "typescript", Key: key, Severity: "error"})
		}
		show := func(s string) string { return s }
		judge, done := against(t.Context(), book, AuditPlugins{}, show)
		b := audit.Binding{Rule: "a", Tool: tool, Key: key}
		got, _ := judge(b, c.entry)
		if (got != "") != c.weaker {
			t.Errorf("%s: against says %q, want weaker %v", c.name, got, c.weaker)
		}
		if c.weaker && slices.Equal(c.rules, trial) && !strings.HasSuffix(got, "has severity warning") {
			t.Errorf("%s: against says %q, want the severity the entry is built at", c.name, got)
		}
		if got, _ := weigh(book, show)(b, c.entry); (got != "") != c.weaker {
			t.Errorf("%s: weigh says %q, want weaker %v", c.name, got, c.weaker)
		}
		seen := link.Observe(tool, "typescript", []plugin.Entry{c.entry}, idx.PresetEntries()).Entries[0]
		if (seen.Word == model.ObservedWeaker) != c.weaker {
			t.Errorf("%s: explain says %q, want weaker %v", c.name, seen.Word, c.weaker)
		}
		if err := done(); err != nil {
			t.Fatal(err)
		}
	}
}
