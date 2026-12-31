package root

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-shell/shell"

	"github.com/birdtable/gragas/internal/exit"
)

// TestARefusedFirstRuleGivesTheCommandForTheRunsShell: the command rule new
// refuses with, where no layer is said, is written for the shell of the run,
// as a plan's line is; words that hold a name of the names list are typed by
// hand, --layer and all.
// Risk: the command is pasted into cmd and breaks apart, or a rule is planned
// with the mask's text for its statement.
func TestARefusedFirstRuleGivesTheCommandForTheRunsShell(t *testing.T) {
	t.Parallel()
	const list, name = "/work/private/list.txt", "zorblax"
	const before = "run, with one of them: "
	for _, tc := range []struct {
		name      string
		d         shell.Dialect
		statement string
		byHand    bool
	}{
		{"posix", shell.POSIX, "Wrap errors.", false},
		{"cmd", shell.Cmd, "Wrap errors.", false},
		{"powershell", shell.PowerShell, "Wrap errors.", false},
		{"a name of the list", shell.POSIX, "Ask " + name + " first.", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			args := []string{"new", "--concern", "rust.errors", "--statement", tc.statement, "--strength", "must"}
			var out strings.Builder
			j := ruleStoreRun(t, append(slices.Clone(args), "--json")...)
			j.sc.out.Seed(".", map[string]string{storedAt: storedRule, "history.jsonl": "", "rulebook.json": "{}\n",
				"tags.jsonl": `{"description":"d","dimension_id":"layer","position":1,"tag_id":"core"}` + "\n" + `{"description":"d","dimension_id":"part","position":2,"tag_id":"rust"}` + "\n"})
			j.sc.out.SeedOutside(list, "\\b"+name+"\\b\n")
			j.p.Config.NamesFile, j.p.Dialect, j.p.Stdout = list, tc.d, &out
			if code := j.run(); code != exit.Refused {
				t.Fatalf("exit %d, want refused:\n%s\n%s", code, out.String(), j.told())
			}
			var doc struct {
				Next string `json:"next"`
			}
			if err := json.Unmarshal([]byte(out.String()), &doc); err != nil {
				t.Fatalf("the answer is no document: %v\n%s", err, j.told())
			}
			if tc.byHand {
				if strings.Contains(out.String(), name) || !strings.Contains(doc.Next, "by hand") || !strings.Contains(doc.Next, "--layer <layer>") || strings.Contains(doc.Next, "gragas rule new") {
					t.Errorf("next = %q, want the command said to be typed by hand with --layer <layer>", doc.Next)
				}
				return
			}
			_, line, found := strings.Cut(doc.Next, before)
			want := append(append([]string{"gragas", "rule"}, args...), "--layer", "<layer>")
			if got, err := typedInto(tc.d, line); !found || err != nil || !slices.Equal(got, want) {
				t.Errorf("next = %q, which splits into %q (%v), want %q", doc.Next, got, err, want)
			}
		})
	}
}
