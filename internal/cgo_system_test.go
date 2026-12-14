package internal

import (
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// systemsOf is the systems a Taskfile var of the form NAME: [a/b, c/d] lists.
func systemsOf(t *testing.T, name string) []string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^  ` + name + `: \[([^\]]*)\]`).FindStringSubmatch(read(t, "Taskfile.yml"))
	if m == nil {
		t.Fatalf("the Taskfile has no var %s of systems", name)
	}
	return strings.Fields(strings.ReplaceAll(m[1], ",", " "))
}

// coveredRows is the system and engine row of each line of gate/cgo-covered.txt.
func coveredRows(t *testing.T) map[string]string {
	t.Helper()
	rows := map[string]string{}
	for line := range strings.SplitSeq(read(t, "gate/cgo-covered.txt"), "\n") {
		if f := strings.Fields(line); len(f) == 2 && !strings.HasPrefix(line, "#") {
			rows[f[0]] = f[1]
		}
	}
	return rows
}

// TestEverySystemOfThePerSystemLegsIsCoveredByAnEngineRow holds that each
// system of CROSS, VET_LINUX and VET_OTHER has a row in gate/cgo-covered.txt,
// and that each row names a target of the release's engine rows.
// Planted failure: a system dropped from the file, or a row that names no
// engine target.
func TestEverySystemOfThePerSystemLegsIsCoveredByAnEngineRow(t *testing.T) {
	t.Parallel()
	rows := coveredRows(t)
	var systems []string
	for _, name := range []string{"CROSS", "VET_LINUX", "VET_OTHER"} {
		systems = append(systems, systemsOf(t, name)...)
	}
	for _, s := range systems {
		if rows[s] == "" {
			t.Errorf("%s has no row in gate/cgo-covered.txt, so its legs end red", s)
		}
	}
	for s, row := range rows {
		if !strings.Contains(engineTargets, `"target": "`+row+`"`) {
			t.Errorf("gate/cgo-covered.txt covers %s by %s, which is no target of the engine rows", s, row)
		}
		if !slices.Contains(systems, s) {
			t.Errorf("gate/cgo-covered.txt covers %s, which no leg lists", s)
		}
	}
}

// TestACgoLegRunsOnTheHostAndNamesTheRowForAForeignSystemAndIsRedForAnUncovered
// runs gate/cgo-system.sh with a planted host: the host's system runs, a
// covered foreign one is skipped with its engine row named, and one no row
// covers is red.
func TestACgoLegRunsOnTheHostAndNamesTheRowForAForeignSystemAndIsRedForAnUncovered(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		system, out, stderr string
		red                 bool
	}{
		{"linux/amd64", "run", "", false},
		{"darwin/arm64", "skip", "engine row darwin_arm64", false},
		{"plan9/mips", "", "no row of gate/cgo-covered.txt covers it", true},
	} {
		cmd := exec.CommandContext(t.Context(), "sh", "gate/cgo-system.sh", "vet", c.system) //nolint:gosec // c.system is a constant of the table above
		cmd.Dir = ".."
		cmd.Env = append(configtest.Inherited(), "CGO_HOST_SYSTEM=linux/amd64")
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if (err != nil) != c.red {
			t.Errorf("%s: error %v, want red %v", c.system, err, c.red)
		}
		if strings.TrimSpace(string(out)) != c.out {
			t.Errorf("%s: printed %q, want %q", c.system, out, c.out)
		}
		if !strings.Contains(stderr.String(), c.stderr) {
			t.Errorf("%s: said %q, want %q in it", c.system, stderr.String(), c.stderr)
		}
	}
}

// TestThePerSystemLegsAskTheCgoGateAndRunWithCgoOn holds the three members:
// each asks gate/cgo-system.sh first, reads ./... with CGO_ENABLED=1, and takes
// no cgo-off list. Planted failure: a member back to CGO_ENABLED=0 or without
// the question.
func TestThePerSystemLegsAskTheCgoGateAndRunWithCgoOn(t *testing.T) {
	t.Parallel()
	for _, leg := range []struct{ member, name string }{{"vet-system", "vet"}, {"vuln-system", "vuln"}, {"licences-system", "licences"}} {
		body := taskSection(t, leg.member)
		for _, want := range []string{"sh gate/cgo-system.sh " + leg.name + " {{.PLATFORM}}", "CGO_ENABLED=1", "./..."} {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %q", leg.member, want)
			}
		}
		for _, bad := range []string{"CGO_ENABLED=0", "cgo-free"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s holds %q", leg.member, bad)
			}
		}
		plant := strings.Replace(body, "sh gate/cgo-system.sh", "true", 1)
		if plant == body {
			t.Errorf("%s: the plant changed nothing", leg.member)
		}
	}
}
