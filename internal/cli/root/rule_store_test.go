package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const storedRule = `{"origin":"authored","replaced_by_rule_id":null,"rule_id":"go.style.1","statement":"Wrap errors.","status":"active","strength":"must"}` + "\n"

func ruleStoreRun(t *testing.T, args ...string) *journalProcess {
	t.Helper()
	j := newJournal(t, map[string]string{"rules.jsonl": storedRule, "history.jsonl": "", "rulebook.jsonl": "{}\n"}, append([]string{"rule"}, args...)...)
	j.sc.out.SeedStore(porttest.StoreSeed{})
	j.sc.out.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
	j.p.History = func(string) (port.History, error) { return j.p.World.History, nil }
	return j
}

// TestARuleWordOverTheStoreWritesNothingWithoutApply: rule new, edit and
// retire show the plan and end declined, naming the same command with
// --apply; no file is touched until it is given, and then one rule line and
// one history entry change.
// Risk: a rule word that writes without --apply, or one that writes more than
// the rule's line and the entry.
func TestARuleWordOverTheStoreWritesNothingWithoutApply(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"new", "--concern", "go.style", "--statement", "Name returns.", "--strength", "should"},
		{"edit", "go.style.1", "--strength", "should"},
		{"retire", "go.style.1"},
	} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			j := ruleStoreRun(t, args...)
			if code := j.run(); j.sc.closing() != model.Declined {
				t.Fatalf("exit %d: %s", code, j.told())
			}
			if rules, _ := j.sc.out.File(j.root, "rules.jsonl"); rules != storedRule {
				t.Errorf("rules.jsonl changed without --apply:\n%s", rules)
			}
			if hist, _ := j.sc.out.File(j.root, "history.jsonl"); hist != "" {
				t.Errorf("history.jsonl changed without --apply:\n%s", hist)
			}
			if !strings.Contains(j.told(), "--apply") {
				t.Errorf("the ending does not name --apply:\n%s", j.told())
			}

			a := ruleStoreRun(t, append(args, "--apply")...)
			if code := a.run(); code != exit.Done {
				t.Fatalf("exit %d: %s", code, a.told())
			}
			hist, _ := a.sc.out.File(a.root, "history.jsonl")
			if strings.Count(hist, "\n") != 1 || !strings.Contains(hist, `"kind":"`+args[0]+`"`) {
				t.Errorf("history.jsonl is not one %s entry:\n%s", args[0], hist)
			}
		})
	}
}
