package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestASecondTypedYesIsARunOfItsOwn: two plans a person says yes to in one
// project are both applied. A plan without --apply has no run record, and the
// journal takes each run id once.
//
// Risk: the second yes of a project is refused.
func TestASecondTypedYesIsARunOfItsOwn(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	for _, version := range []string{"1.1.0", "1.2.0"} {
		next := releaseFile(strings.Replace(demoBundle(t), `"version": "0.9.0"`, `"version": "`+version+`"`, 1))
		j.sc.out.SeedAnnotatedRelease(lineFrom, "v"+version, "demo", map[string]string{rulebookFile: next})
		j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json")})
		j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"yes"}})
		j.p.Args = []string{"upgrade", "--to", version}
		if code := j.run(); code != exit.Done {
			t.Fatalf("the yes to %s ends %d\n%s", version, code, j.told())
		}
	}
}
