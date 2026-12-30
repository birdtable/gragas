package root

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckStatusAndExplainSayTheSameOfAnEntryForATierRule: the three commands
// are asked with the one tier table, so an entry of the checks file for a rule
// the tier contract holds is no-effect in each, and wired in each where the
// build carries no table.
// Planted failure: a command asked without the table, which says wired.
func TestCheckStatusAndExplainSayTheSameOfAnEntryForATierRule(t *testing.T) {
	t.Parallel()
	const rule = "std.errors.2"
	w := porttest.NewWorld(t)
	w.SeedAssets(map[string]string{
		coreapi.SystemsTableFile: readFile(t, "../../host/assets/audit/systems.json"),
		coreapi.TiersFile:        strings.ReplaceAll(readFile(t, "../../host/assets/audit/tiers.json"), "gates.command.1", rule),
	})
	tiers := coreapi.LoadTiers(w.Ports().Assets)
	if tiers.Refused != "" {
		t.Fatalf("the tier table is refused: %s", tiers.Refused)
	}
	for how, c := range map[string]struct {
		tiers coreapi.TierTable
		want  model.HeldState
	}{
		"with the table": {tiers, model.HeldIsNoEffect},
		"with no table":  {coreapi.TierTable{}, model.HeldIsWired},
	} {
		for name, args := range map[string][]string{"check": {"check"}, "status": {"status"}, "explain": {"explain", rule}} {
			t.Run(name+"/"+how, func(t *testing.T) {
				t.Parallel()
				j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:std", "--apply")
				j.sc.out.Seed(filepath.FromSlash("/"), nil)
				j.run()
				j.sc.out.Seed(".", map[string]string{
					".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json"),
					"go.mod": "module example.org/p\n", ".husky/pre-push": "make errors\n",
					".gragas/checks.json": `{"checks":[{"command":"make errors","rule":"` + rule + `","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n",
				})
				var out strings.Builder
				j.p.Tiers, j.p.Args, j.p.Stdout = c.tiers, append(args, "--json"), &out
				code := j.run()
				var got struct {
					ProjectChecks []model.HeldRow `json:"project_checks"`
					Says          struct {
						ProjectChecks []model.HeldRow `json:"project_checks"`
					} `json:"says"`
				}
				if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
					t.Fatalf("exit %d, %v in:\n%s", code, err, out.String())
				}
				rows := append(got.ProjectChecks, got.Says.ProjectChecks...)
				if len(rows) != 1 || rows[0].State != c.want {
					t.Errorf("exit %d, rows %+v, want one that is %s\n%.1500s", code, rows, c.want, out.String())
				}
			})
		}
	}
}
