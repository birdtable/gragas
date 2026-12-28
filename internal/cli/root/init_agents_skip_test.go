package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestInitAgentsJudgesASkipsUntilByTheDay: init --agents answers the project's
// rules on the day of the run, so a skip with until is judged there as check
// judges it.
// Risk: files written with a rule a waiver leaves out, which check then calls
// out of date.
func TestInitAgentsJudgesASkipsUntilByTheDay(t *testing.T) {
	t.Parallel()
	pin := `{"format":1,"rulebooks":[{"name":"demo","source":"` + lineFrom + `","version":"1.0.0"}],` +
		`"skip":[{"owner":"A Person","reason":"moving","rule":"std.errors.1","until":"2099-01-01"}],"tags":["part:std"]}` + "\n"
	j := withHarness(t, map[string]string{pinPath: pin, "go.mod": "module demo\n\ngo 1.26\n", "a.go": "package demo\n"},
		"--agents", "helper", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("exit %d\n%s", code, j.told()+sayOf(j))
	}
	answered := ""
	for _, load := range j.sc.out.StoreLoaded() {
		for _, f := range load.Files {
			if f.Name == "rule_answers.jsonl" {
				answered = string(f.Data)
			}
		}
	}
	if !strings.Contains(answered, `"left_out"`) {
		t.Errorf("the answers the files were written from do not leave the rule out: %q", answered)
	}
}
