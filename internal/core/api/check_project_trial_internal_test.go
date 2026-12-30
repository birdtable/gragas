package coreapi

import (
	"cmp"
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
		bound  model.Severity // "" is error
		entry  plugin.Entry
		weaker bool
		apart  bool // the second rule binds the key at another target
	}{
		{"on trial at warning", trial, "", as(plugin.SeverityWarning), false, false},
		{"on trial, off", trial, "", off, true, false},
		{"on trial below warning", trial, "", as(plugin.SeverityInfo), true, false},
		{"an active rule holds it too", both, "", as(plugin.SeverityWarning), true, false},
		{"an active rule holds the key at another target", both, "", as(plugin.SeverityWarning), false, true},
		{"active at warning", active, "", as(plugin.SeverityWarning), true, false},
		{"on trial at error", trial, "", as(plugin.SeverityError), false, false},
		{"on trial, bound at info, at info", trial, model.SeverityInfo, as(plugin.SeverityInfo), false, false},
		{"on trial, bound at info, off", trial, model.SeverityInfo, off, true, false},
		{"on trial, the tool has no severity", trial, "", plugin.Entry{Key: key, On: true}, false, false},
	} {
		var book model.Book
		var idx project.Index
		bound := cmp.Or(c.bound, model.SeverityError)
		for i, status := range c.rules {
			id := []string{"a", "b"}[i]
			target := model.TargetType("typescript")
			if c.apart && i > 0 {
				target = "javascript"
			}
			bd := model.Binding{Tool: tool, Target: target, Key: key, Severity: bound}
			book.Rules = append(book.Rules, model.Rule{ID: model.RuleID(id), Status: status, Bindings: []model.Binding{bd}})
			idx.Rows = append(idx.Rows, project.IndexRow{ID: id, Standing: string(status)})
			idx.Preset = append(idx.Preset, project.IndexBinding{Rule: id, Tool: tool, Target: string(target), Key: key, Severity: string(bound)})
		}
		show := func(s string) string { return s }
		judge, done := against(t.Context(), book, AuditPlugins{}, show, everyRule)
		b := audit.Binding{Rule: "a", Tool: tool, Key: key}
		got, _ := judge(b, c.entry)
		if (got != "") != c.weaker {
			t.Errorf("%s: against says %q, want weaker %v", c.name, got, c.weaker)
		}
		if c.weaker && slices.Equal(c.rules, trial) && !strings.HasSuffix(got, "has severity "+string(builtAt(bound))) {
			t.Errorf("%s: against says %q, want the severity the entry is built at", c.name, got)
		}
		if got, _ := weigh(book, show, everyRule)(b, c.entry); (got != "") != c.weaker {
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

// builtAt is the severity an entry on trial bound at s is built at: only error
// is lowered.
func builtAt(s model.Severity) model.Severity {
	if s == model.SeverityError {
		return model.SeverityWarning
	}
	return s
}

// everyRule judges every rule, as a release does.
func everyRule(model.RuleID) bool { return true }

// TestAKeyAtASecondTargetOfAOneTargetToolHasOneEntry: ast-grep serves source
// alone, so a key on trial there and in force at another target is built as
// one entry, the trial rule's, and check holds the rule in force to it. An
// entry needs no target for this.
func TestAKeyAtASecondTargetOfAOneTargetToolHasOneEntry(t *testing.T) {
	t.Parallel()
	const tool, key = "ast-grep", "no-println"
	on := func(id string, status model.Status, target model.TargetType) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: status, Bindings: []model.Binding{{Tool: tool, Target: target, Key: key, Severity: model.SeverityError}}}
	}
	book := model.Book{Rules: []model.Rule{on("code.a.1", model.Trial, model.TargetSource), on("code.a.2", model.Active, model.TargetConfig)}}
	entries, notes := link.Shippable(book, link.ChainOf(book, nil), func(string) bool { return true },
		func(string) ([]model.TargetType, bool) { return []model.TargetType{model.TargetSource}, true })
	if len(entries[tool]) != 1 || !entries[tool][0].Trial {
		t.Fatalf("entries %+v", entries[tool])
	}
	if want := "code.a.2: ast-grep config no-println is not shipped: the tool does not cover that target"; !slices.Equal(notes, []string{want}) {
		t.Errorf("notes %q", notes)
	}
	warning := plugin.SeverityWarning
	built := plugin.Entry{Key: key, On: true, Severity: &warning}
	show := func(s string) string { return s }
	for rule, weaker := range map[string]bool{"code.a.1": false, "code.a.2": true} {
		got, _ := weigh(book, show, everyRule)(audit.Binding{Rule: rule, Tool: tool, Key: key}, built)
		if (got != "") != weaker {
			t.Errorf("%s: weigh says %q, want weaker %v", rule, got, weaker)
		}
	}
}
