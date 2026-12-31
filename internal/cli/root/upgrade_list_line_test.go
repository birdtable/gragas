package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// appliedUpgradeLine runs upgrade, takes the one line its plan ends on, and runs it.
func appliedUpgradeLine(t *testing.T, j *journalProcess) []string {
	t.Helper()
	from := len(j.sc.out.Shown)
	j.p.Args = []string{"upgrade"}
	if code := j.run(); code != exit.Declined {
		t.Fatalf("upgrade ends %d, want a plan declined\n%s", code, j.told())
	}
	var lines []string
	for _, s := range j.sc.out.Shown[from:] {
		for _, b := range s.Blocks() {
			if c, ok := b.(model.Closing); ok {
				lines = c.Next()
			}
		}
	}
	if len(lines) != 1 {
		t.Fatalf("the plan ends on %q, want one line", lines)
	}
	words, err := splitLine(strings.TrimPrefix(lines[0], "gragas "))
	if err != nil {
		t.Fatal(err)
	}
	// a Seed replaces the folder, and the run's state is read again
	j.p.Args = words
	if code := j.run(); code != exit.Done {
		t.Fatalf("the line %q ends %d\n%s", lines[0], code, j.told())
	}
	return words
}

// TestAnUpgradeOfTheListPrintsALineThatApplies: the line a plan prints for a
// rulebook added to the pin, and for one taken out, runs as it is printed. The
// first holds the release by its hash; neither names a release with --to.
//
// Risk: the line a person is told to run is refused.
func TestAnUpgradeOfTheListPrintsALineThatApplies(t *testing.T) {
	t.Parallel()
	j := twoInit(t, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	book := strings.Replace(strings.Replace(demoBundle(t), `"name": "demo"`, `"name": "second"`, 1), `"version": "0.9.0"`, `"version": "1.2.0"`, 1)
	j.sc.out.SeedAnnotatedRelease(secondLineFrom, "v1.2.0", "second", map[string]string{rulebookFile: releaseFile(strings.ReplaceAll(book, `"statement": "`, `"statement": "Apart. `))})
	pin, lock := j.file(pinPath), j.file(".gragas/lock.json")
	entry := `,{"name":"second","source":"` + secondLineFrom + `","version":"1.2.0"}]`
	at := strings.Index(pin, "]")
	two := pin[:at] + entry + pin[at+1:]
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: two, ".gragas/lock.json": lock})
	words := appliedUpgradeLine(t, j)
	if slices.Contains(words, "--to") || !slices.Contains(words, "--content-hash") {
		t.Errorf("the line for a rulebook that comes is %q", words)
	}
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: pin, ".gragas/lock.json": j.file(".gragas/lock.json")})
	words = appliedUpgradeLine(t, j)
	if slices.Contains(words, "--to") || slices.Contains(words, "--content-hash") {
		t.Errorf("the line for a rulebook that goes is %q", words)
	}
}
