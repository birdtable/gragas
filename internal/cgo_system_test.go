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
		cmd := exec.CommandContext(t.Context(), "sh", "gate/cgo-system.sh", "vet")
		cmd.Dir = ".."
		cmd.Env = append(configtest.Inherited(), "CGO_HOST_SYSTEM=linux/amd64", "CGO_SYSTEM="+c.system)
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

// legProblems names what a per-system member lacks: the question to
// gate/cgo-system.sh for its leg and system, the run with cgo on over the whole tree,
// and no cgo-off or cgo-free left.
func legProblems(body, leg, system string) []string {
	var bad []string
	for _, want := range []string{"sh gate/cgo-system.sh " + leg + " " + system, "CGO_ENABLED=1", "./..."} {
		if !strings.Contains(body, want) {
			bad = append(bad, "lacks "+want)
		}
	}
	for _, no := range []string{"CGO_ENABLED=0", "cgo-free"} {
		if strings.Contains(body, no) {
			bad = append(bad, "holds "+no)
		}
	}
	return bad
}

// TestThePerSystemLegsAskTheCgoGateAndRunWithCgoOn holds the four members
// (vet-system, vuln-system, licences-system, cross): each asks
// gate/cgo-system.sh first, reads ./... with CGO_ENABLED=1, and takes no
// cgo-off list. Planted failure, red for every member: the question dropped, cgo
// off, a package list in place of ./... .
func TestThePerSystemLegsAskTheCgoGateAndRunWithCgoOn(t *testing.T) {
	t.Parallel()
	for _, leg := range []struct{ member, name, system string }{
		{"vet-system", "vet", "{{.PLATFORM}}"},
		{"vuln-system", "vuln", "{{.PLATFORM}}"},
		{"licences-system", "licences", "{{.PLATFORM}}"},
		{"cross", "cross", "{{.ITEM.PLATFORM}}"},
	} {
		body := taskSection(t, leg.member)
		if bad := legProblems(body, leg.name, leg.system); len(bad) != 0 {
			t.Errorf("%s: %v", leg.member, bad)
		}
		plants := map[string]string{
			"the gate question dropped": strings.Replace(body, "sh gate/cgo-system.sh", "true", 1),
			"cgo off":                   strings.Replace(body, "CGO_ENABLED=1", "CGO_ENABLED=0", -1),
			"a package list":            strings.Replace(body, "./...", "./cmd/...", -1),
		}
		for what, plant := range plants {
			if plant == body || len(legProblems(plant, leg.name, leg.system)) == 0 {
				t.Errorf("%s with %s is not red", leg.member, what)
			}
		}
	}
}
