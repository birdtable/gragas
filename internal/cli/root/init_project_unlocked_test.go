package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// unlockedInit is releasedInit in a folder with a pin of release 1.0.0 and no
// lock, where the source holds a newer release too.
func unlockedInit(t *testing.T, more map[string]string, args ...string) *journalProcess {
	t.Helper()
	_, hash := releasedInit(t, nil)
	j, _ := releasedInit(t, more, args...)
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{rulebookFile: releaseFile("{}\n")})
	j.sc.out.Seed(".", map[string]string{pinPath: `{"content_hash":"` + hash + `","format":1,"rulebook":"demo","source":"` + lineFrom +
		`","tags":["part:base","kind:go"],"version":"1.0.0"}` + "\n"})
	return j
}

// TestInitMakesTheLockAPinLacksAndItsLineDoesTheSame: over a pin of a built
// release with no lock, init asks nothing but its yes, though it could, and
// plans the pin's own release and not the newest. The line the plan ends on
// names that release and its hash; typed as it is, it makes the lock and leaves
// the pin, and over a tag moved in between it is refused.
// Risk: a project moved to another release by a deleted lock.
func TestInitMakesTheLockAPinLacksAndItsLineDoesTheSame(t *testing.T) {
	t.Parallel()
	_, hash := releasedInit(t, nil)
	for name, args := range map[string][]string{
		"no flag":             nil,
		"the pin's own words": {"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--content-hash", hash, "--parts", "base", "--kinds", "go"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := unlockedInit(t, nil, args...)
			j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"n"}})
			line := applyLine(t, j)
			if len(j.sc.out.Asked) != 1 {
				t.Errorf("init asked %q, want its yes alone", j.sc.out.Asked)
			}
			for flag, want := range map[string]string{"--version": "1.0.0", "--content-hash": hash} {
				if at := slices.Index(line, flag); at < 0 || line[at+1] != want {
					t.Errorf("the line is %q, want %s %s in it", line, flag, want)
				}
			}
			typed := unlockedInit(t, nil, line...)
			pin := typed.file(pinPath)
			if code := typed.run(); code != exit.Done || typed.file(pinPath) != pin || !strings.Contains(typed.file(".gragas/lock.json"), hash) {
				t.Errorf("the line ends %d, want the lock made and the pin as it was\n%s", code, typed.told())
			}
			moved := unlockedInit(t, map[string]string{"changelog.json": "{}\n"}, line...)
			if code := moved.run(); code != exit.Refused || moved.has(".gragas/lock.json") || !strings.Contains(moved.told(), "hash-mismatch") {
				t.Errorf("over a tag moved the line ends %d, want it refused by the hash\n%s", code, moved.told())
			}
		})
	}
}

// TestInitRefusesAFlagThePinWithNoLockDoesNotSay: each flag that says something
// else than the pin, an empty one too, ends refused with exit code 5 and is
// named, and no file is written.
func TestInitRefusesAFlagThePinWithNoLockDoesNotSay(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"a version":      {"--version", "1.1.0"},
		"a source":       {"--from", "https://example.test/elsewhere.git"},
		"a part more":    {"--parts", "base,std"},
		"another kind":   {"--kinds", "library"},
		"an empty kind":  {"--kinds", ""},
		"a rulebook":     {"--rulebook", "elsewhere"},
		"a content hash": {"--content-hash", "t2:" + strings.Repeat("0", 64)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := unlockedInit(t, nil, append(slices.Clone(args), "--apply")...)
			pin := j.file(pinPath)
			code := j.run()
			if said := j.told() + sayOf(j); code != exit.Refused || j.sc.closing() != model.Refused || !strings.Contains(said, "leave "+args[0]+" out") {
				t.Errorf("exit %d, want it refused and %s named\n%s", code, args[0], said)
			}
			if j.file(pinPath) != pin || j.has(".gragas/lock.json") {
				t.Error("a refused init wrote into the project")
			}
		})
	}
}
