package coreapi

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestAWrappedGitleaksCountsForTheSecretsScan: hatch leak runs gitleaks over
// the tree, so a pre-push that runs it holds the secrets member as one that
// names gitleaks does. A command that names neither still lacks it. Risk: a
// project that wraps the scan is told it runs none.
func TestAWrappedGitleaksCountsForTheSecretsScan(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../host/assets/audit/tiers.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tiers, err := tierRows(data)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		cmd  string
		lack bool
	}{
		"gitleaks itself":    {"gitleaks detect", false},
		"the wrapped scan":   {"hatch leak", false},
		"neither of the two": {"echo scan", true},
	} {
		in := audit.TierInput{
			Repo:    fstest.MapFS{"go.mod": {Data: []byte("module example.org/p\n")}, "Taskfile.yml": {Data: []byte("version: '3'\ntasks:\n  pre-push:\n    cmds:\n      - " + c.cmd + "\n")}},
			Sources: []audit.Source{{Tool: audit.TaskTool, Files: []string{"Taskfile.yml"}}},
			Tiers:   tiers,
		}
		lacks := false
		for _, f := range audit.CheckTiers(in).Findings {
			if f.Rule == "supply.secrets.1" && strings.Contains(f.Missing, "no gitleaks member") {
				lacks = true
			}
		}
		if lacks != c.lack {
			t.Errorf("%s: lacks the secrets member = %v, want %v", name, lacks, c.lack)
		}
	}
}
