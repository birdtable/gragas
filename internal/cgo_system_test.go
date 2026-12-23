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

// cgoLeg is gate/cgo-system.sh asked by one leg that calls it.
func cgoLeg(t *testing.T, leg string) *exec.Cmd {
	t.Helper()
	switch leg {
	case "cross":
		return exec.CommandContext(t.Context(), "sh", "gate/cgo-system.sh", "cross")
	case "licences":
		return exec.CommandContext(t.Context(), "sh", "gate/cgo-system.sh", "licences")
	case "vet":
		return exec.CommandContext(t.Context(), "sh", "gate/cgo-system.sh", "vet")
	case "vuln":
		return exec.CommandContext(t.Context(), "sh", "gate/cgo-system.sh", "vuln")
	}
	t.Fatalf("no leg %s", leg)
	return nil
}

// TestACgoLegRunsOnTheHostAndNamesTheRowForAForeignSystemAndIsRedForAnUncovered
// runs gate/cgo-system.sh with a planted host, for each leg that calls it: the
// host's system runs, a covered foreign one is skipped with its engine row
// named, one no row covers is red, and on a host no row covers the skip says
// the leg is not run. No host with a row is ever told that.
func TestACgoLegRunsOnTheHostAndNamesTheRowForAForeignSystemAndIsRedForAnUncovered(t *testing.T) {
	t.Parallel()
	type planted struct {
		host, system, out, stderr string
		red, notRun               bool
	}
	cases := []planted{
		{"linux/amd64", "darwin/arm64", "skip", "engine row darwin_arm64", false, false},
		{"linux/amd64", "plan9/mips", "", "no row of gate/cgo-covered.txt covers it", true, false},
		{"plan9/mips", "linux/amd64", "skip", "not run:", false, true},
	}
	for system := range coveredRows(t) {
		cases = append(cases, planted{system, system, "run", "", false, false})
	}
	for _, leg := range []string{"cross", "licences", "vet", "vuln"} {
		for _, c := range cases {
			cmd := cgoLeg(t, leg)
			cmd.Dir = ".."
			cmd.Env = append(configtest.Inherited(), "CGO_HOST_SYSTEM="+c.host, "CGO_SYSTEM="+c.system)
			var stderr strings.Builder
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if (err != nil) != c.red {
				t.Errorf("%s: %s on %s: error %v, want red %v\n%s", leg, c.system, c.host, err, c.red, stderr.String())
			}
			if got := strings.TrimSpace(string(out)); got != c.out {
				t.Errorf("%s: %s on %s: printed %q, want %q", leg, c.system, c.host, got, c.out)
			}
			if !strings.Contains(stderr.String(), c.stderr) {
				t.Errorf("%s: %s on %s: said %q, want %q in it", leg, c.system, c.host, stderr.String(), c.stderr)
			}
			if strings.Contains(stderr.String(), leg+": not run:") != c.notRun {
				t.Errorf("%s: %s on %s: said %q, want a not run line %v", leg, c.system, c.host, stderr.String(), c.notRun)
			}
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
			"cgo off":                   strings.ReplaceAll(body, "CGO_ENABLED=1", "CGO_ENABLED=0"),
			"a package list":            strings.ReplaceAll(body, "./...", "./cmd/..."),
		}
		for what, plant := range plants {
			if plant == body || len(legProblems(plant, leg.name, leg.system)) == 0 {
				t.Errorf("%s with %s is not red", leg.member, what)
			}
		}
	}
}
