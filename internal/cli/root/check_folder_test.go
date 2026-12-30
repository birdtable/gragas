package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// typedElsewhere is what a run says whose lines are typed in another folder.
const typedElsewhere = "The lines this run prints are typed in"

// TestCheckOfANamedFolder: check <folder> ends as a run started there does and
// says once where its lines are typed; the working folder, named or not, says
// nothing of it; a folder that is not one is a usage error.
//
// Risk: a line typed where the person stands, which acts on another project.
func TestCheckOfANamedFolder(t *testing.T) {
	t.Parallel()
	j := project(t)
	other := j.sc.out.Seed("other", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json")})
	j.sc.out.SeedRepo(other, porttest.Repo{})

	for _, args := range [][]string{{"check"}, {"check", "."}} {
		j.sc.out.Said, j.sc.out.Shown = nil, nil
		j.p.Args = args
		j.run()
		if said := inOneLine(j.told() + sayOf(j)); strings.Contains(said, typedElsewhere) {
			t.Errorf("%q says its lines are typed elsewhere:\n%s", args, said)
		}
	}

	j.sc.out.Said, j.sc.out.Shown = nil, nil
	j.p.Args = []string{"check", "other"}
	code := j.run()
	said := inOneLine(j.told() + sayOf(j))
	if !strings.Contains(said, typedElsewhere+" other, not in the working folder.") || code == exit.Usage {
		t.Errorf("check other: exit %d\n%s", code, said)
	}
	// the line the run ends on is one of those the sentence is about
	if !strings.Contains(said, "gragas ") {
		t.Errorf("check other prints no line to type:\n%s", said)
	}

	for _, args := range [][]string{{"check", ""}, {"check", "other", "other"}} {
		runs(t, j, exit.Usage, args...)
	}
	// CI takes the folder; it refuses --try-rulebook alone
	j.sc.out.Said, j.sc.out.Shown = nil, nil
	j.p.Args = []string{"check", "other", "--ci"}
	if code := j.run(); code == exit.Usage {
		t.Errorf("check other --ci: exit %d\n%s", code, j.told()+sayOf(j))
	}
}

// TestCheckWithCIReadsNoTriedFolder: --ci alone, with no variable of a CI set,
// refuses --try-rulebook before the folder is asked: it was never made here, and
// the stand-in ends the test of a run that opens it. Without --ci a folder is read.
//
// Risk: a CI job is judged by a rulebook nobody released.
func TestCheckWithCIReadsNoTriedFolder(t *testing.T) {
	t.Parallel()
	const byCI = "a CI run is not judged by one"
	j := project(t)
	j.p.Args = []string{"check", "--ci", "--try-rulebook", "absent"}
	code := j.run()
	if said := inOneLine(j.told() + sayOf(j)); code != exit.NotReady || !strings.Contains(said, byCI) {
		t.Errorf("with --ci: exit %d, want %d and %q:\n%s", code, exit.NotReady, byCI, said)
	}

	j = project(t)
	j.sc.out.Seed("book", map[string]string{"rulebook.yaml": "x"})
	j.p.Args = []string{"check", "--try-rulebook", "book"}
	j.run()
	if said := inOneLine(j.told() + sayOf(j)); strings.Contains(said, byCI) || !strings.Contains(said, "the rulebook folder book") {
		t.Errorf("without --ci, want the folder read:\n%s", said)
	}
}
