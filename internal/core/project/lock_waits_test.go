package project_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheLockHoldsTheRulesThatWait: a row for each entry of a rule that waits
// is written in order and read back, a value of false or [] among them; a lock
// where nothing waits has no such member; and a row that says too little, or
// one entry twice, is not written.
func TestTheLockHoldsTheRulesThatWait(t *testing.T) {
	t.Parallel()
	none, err := project.WriteLockRecord(aLock())
	if err != nil || strings.Contains(string(none), "waits") {
		t.Fatalf("a lock where nothing waits: %s, %v", none, err)
	}
	wait := func(rule, key string) model.LockWait {
		return model.LockWait{Rule: model.RuleID(rule), Tool: "lint", Target: model.TargetSource, Key: key, Since: "2026-12-30",
			Waiting: model.LockSetting{Severity: model.SeverityError, Value: []any{}}}
	}
	l := aLock()
	stricter := wait("go/a", "max")
	stricter.Held = &model.LockSetting{Severity: model.SeverityWarning, Value: false, Options: map[string]any{},
		Filled: []model.LockFill{{Rule: "go/a", Options: map[string]any{"in": nil}, Fills: map[string]any{"/in": "src"}}}}
	l.Waits = []model.LockWait{wait("go/b", "max"), stricter}
	out, err := project.WriteLockRecord(l)
	if err != nil {
		t.Fatal(err)
	}
	got, err := project.ReadLockRecord(project.LockPath, out)
	if err != nil {
		t.Fatal(err)
	}
	if want := []model.LockWait{stricter, wait("go/b", "max")}; !reflect.DeepEqual(got.Waits, want) {
		t.Errorf("read %+v, want %+v", got.Waits, want)
	}
	for name, change := range map[string]func(w *model.LockWait){
		"no rule":       func(w *model.LockWait) { w.Rule = "" },
		"no tool":       func(w *model.LockWait) { w.Tool = "" },
		"no key":        func(w *model.LockWait) { w.Key = "" },
		"no target":     func(w *model.LockWait) { w.Target = "" },
		"no day":        func(w *model.LockWait) { w.Since = "30 December" },
		"no severity":   func(w *model.LockWait) { w.Waiting.Severity = "" },
		"held severity": func(w *model.LockWait) { w.Held = &model.LockSetting{Severity: "loud"} },
	} {
		bad := wait("go/a", "max")
		change(&bad)
		l.Waits = []model.LockWait{bad}
		if _, err := project.WriteLockRecord(l); err == nil {
			t.Errorf("%s: written", name)
		}
	}
	l.Waits = []model.LockWait{wait("go/a", "max"), wait("go/a", "max")}
	if _, err := project.WriteLockRecord(l); err == nil {
		t.Error("one entry twice: written")
	}
}
