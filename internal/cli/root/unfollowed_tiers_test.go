package root

import (
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckEndsOnATierFindingOnlyWhereItsRuleIsFollowed: a CLI project that
// follows base alone and has no Taskfile. The tier table as gragas carries it
// cites a rule of gates, so check ends 0 and says so; with a rule of base in that
// place the same tree ends 1.
// Planted failure: a project that does not follow gates ends on gates.command.1.
func TestCheckEndsOnATierFindingOnlyWhereItsRuleIsFollowed(t *testing.T) {
	t.Parallel()
	const missing = "there is no Taskfile.yml, so there are no tiers"
	table := readFile(t, "../../host/assets/audit/tiers.json")
	for name, c := range map[string]struct {
		table string
		code  int
		says  []string
		not   string
	}{
		"gates not followed": {table, 0, []string{"the tier contract belongs to gates"}, missing},
		"its rule followed":  {strings.ReplaceAll(table, "gates.command.1", "base.tiers.1"), 1, []string{missing, "base.tiers.1 (task tiers)"}, "belongs to gates"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.SeedAssets(map[string]string{
				coreapi.SystemsTableFile: readFile(t, "../../host/assets/audit/systems.json"),
				coreapi.CIWordsFile:      readFile(t, "../../host/assets/audit/ci_words.json"),
				coreapi.ReadersFile:      readFile(t, "../../host/assets/audit/readers.json"),
				coreapi.TiersFile:        c.table,
			})
			j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
			j.sc.out.Seed(filepath.FromSlash("/"), nil)
			j.run()
			j.sc.out.Seed(".", map[string]string{
				".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json"),
				"go.mod": "module example.org/p\n",
			})
			var out strings.Builder
			j.p.Readers = coreapi.LoadReaders(w.Ports().Assets)
			j.p.Tiers, j.p.Args, j.p.Stdout = coreapi.LoadTiers(w.Ports().Assets), []string{"check", "--json"}, &out
			code := j.run()
			said := out.String()
			if code != c.code {
				t.Errorf("exit %d, want %d:\n%s", code, c.code, said)
			}
			for _, s := range c.says {
				if !strings.Contains(said, s) {
					t.Errorf("want %q in:\n%s", s, said)
				}
			}
			if strings.Contains(said, c.not) {
				t.Errorf("want no %q in:\n%s", c.not, said)
			}
		})
	}
}
