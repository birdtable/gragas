package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// droppedSaid begins the lines of a replaced pin that the new one lacks.
const droppedSaid = "who still wants one writes it into the new pin"

// replacedProject is init over a pin of a release without tables, which goes,
// with the members more, take among its entry's, and names listed where listed is not "".
func replacedProject(t *testing.T, more, take, listed string, args ...string) *journalProcess {
	t.Helper()
	j, _ := releasedInit(t, presetShipped(), args...)
	j.sc.out.ShipsBuilds(string(j.root), presetShipped())
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v0.8.0", "demo", map[string]string{"rulebook.yaml": "format: 3\nname: demo\n"})
	old := onePin(`"name":"demo","source":"`+lineFrom+`","version":"0.8.0"`+take, `"part:base"`)
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: strings.Replace(old, `{`, `{`+more, 1)})
	if listed != "" {
		j.sc.out.SeedOutside("/outside/names", listed+"\n")
		j.p.Config.NamesFile = "/outside/names"
	}
	return j
}

// TestInitNamesTheLinesThatGoWithAReplacedPin: init over a pin that goes names
// each line of change, level, skip and take it held, in the plan and in --json, a
// listed name hidden on the screen. A pin with no such line says nothing of
// them. Risk: a rule the project raised to an error is quiet after init, and
// nothing said it.
func TestInitNamesTheLinesThatGoWithAReplacedPin(t *testing.T) {
	t.Parallel()
	const lines = `"level":[{"for":"rule:std.errors.1","is":"error"}],"skip":[{"rule":"std.acmecorp.2","reason":"ours"}],`
	const take = `,"take":[{"subject":"testing"}]`
	answers := porttest.Term{Asking: true, Answers: []string{"1.0.0", "", "y"}}

	j := replacedProject(t, lines, take, "acmecorp")
	j.sc.out.SeedTerminal(answers)
	// a yes is to the words shown, so a masked line is asked about by nothing
	if code := j.run(); code != exit.Declined {
		t.Fatalf("exit %d, want the plan shown and nothing asked\n%s", code, j.told())
	}
	told := j.told()
	for _, want := range []string{droppedSaid, `level "rule:std.errors.1"`, `skip "std.<name>.2"`, `take "subject:testing"`} {
		if !strings.Contains(told, want) {
			t.Errorf("the plan lacks %q:\n%s", want, told)
		}
	}
	if strings.Contains(told, "acmecorp") {
		t.Errorf("a listed name is shown:\n%s", told)
	}

	args := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--json"}
	j = replacedProject(t, lines, take, "", args...)
	r, doc := weakerAnswer(t, j, j.p.Args...)
	want := []string{`level "rule:std.errors.1"`, `skip "std.acmecorp.2"`, `take "subject:testing"`}
	if !slices.Equal(r.Dropped, want) {
		t.Errorf("--json drops %q, want %q:\n%s", r.Dropped, want, doc)
	}

	j = replacedProject(t, "", "", "", args...)
	if r, doc := weakerAnswer(t, j, j.p.Args...); r.Dropped != nil || strings.Contains(j.told(), droppedSaid) {
		t.Errorf("a pin with no such line:\n%s\n%s", doc, j.told())
	}
}
