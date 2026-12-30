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
	j, _ := releasedInit(t, more, args...)
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{rulebookFile: releaseFile("{}\n")})
	j.sc.out.Seed(".", map[string]string{pinPath: onePin(`"name":"demo","source":"`+lineFrom+
		`","version":"1.0.0"`, `"part:base","kind:go"`)})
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
		"the pin's own words": {"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--content-hash", hash, "--tags", "part:base,kind:go"},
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
		"a part more":    {"--tags", "part:base,part:std"},
		"another kind":   {"--tags", "part:base,kind:library"},
		"an empty list":  {"--tags", ""},
		"a rulebook":     {"--rulebook", "elsewhere"},
		"a content hash": {"--content-hash", "t2:" + strings.Repeat("0", 64)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := unlockedInit(t, nil, append(slices.Clone(args), "--apply")...)
			pin := j.file(pinPath)
			code := j.run()
			want := "leave " + args[0] + " out"
			if args[0] == "--content-hash" {
				// the pin states no hash: a typed one holds the release fetched
				want = "(hash-mismatch): --content-hash gives " + args[1]
			}
			ends, word := exit.Refused, model.Refused
			if args[1] == "" {
				// an empty list names no part, which no pin can
				ends, word, want = exit.Usage, model.Usage, "name at least one part with --tags"
			}
			if said := j.told() + sayOf(j); code != ends || j.sc.closing() != word || !strings.Contains(said, want) {
				t.Errorf("exit %d, want it refused and %s named\n%s", code, args[0], said)
			}
			if j.file(pinPath) != pin || j.has(".gragas/lock.json") {
				t.Error("a refused init wrote into the project")
			}
		})
	}
}

// TestAProjectWithAnOlderLockIsSetUpAnew: over a lock of format 1, init and init with other parts are refused with the step that
// works, and the project stays as it is. That step, taken, ends in the lock of
// the pin's release, and the pin stays.
// Risk: a person sent from init to upgrade and back. Planted failure: init says
// the project is already pinned.
func TestAProjectWithAnOlderLockIsSetUpAnew(t *testing.T) {
	t.Parallel()
	line := applyLine(t, unlockedInit(t, nil))
	made := unlockedInit(t, nil, line...)
	if code := made.run(); code != exit.Done {
		t.Fatalf("the lock is not made: exit %d\n%s", code, made.told())
	}
	lock := made.file(agentLockPath)
	older := strings.NewReplacer(`"format":4`, `"format":1`, `"package":"",`, "", `"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""},`, "", `,"written":[]`, "").Replace(lock)
	if strings.Contains(older, "package") || strings.Contains(older, "written") || !strings.Contains(older, `"format":1`) {
		t.Fatalf("the older lock is %s", older)
	}
	for name, args := range map[string][]string{"init": nil, "init with other parts": {"--tags", "part:base,part:std"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := unlockedInit(t, nil, args...)
			pin := j.file(pinPath)
			j.sc.out.Seed(".", map[string]string{pinPath: pin, agentLockPath: older}) // a second seed replaces the first
			if pin == "" || j.file(pinPath) != pin || j.file(agentLockPath) != older {
				t.Fatalf("the project does not hold its pin and the older lock: %q", j.file(pinPath))
			}
			code := j.run()
			said := j.told() + sayOf(j)
			if code != exit.Refused || !strings.Contains(said, "the lock is of format 1") || !strings.Contains(said, "use the gragas that wrote it, or") {
				t.Errorf("exit %d, want it refused with the way out\n%s", code, said)
			}
			if j.file(agentLockPath) != older || j.file(pinPath) != pin {
				t.Error("a refused init wrote into the project")
			}
			if err := j.p.World.Writer.Remove(j.root, agentLockPath); err != nil {
				t.Fatal(err)
			}
			j.p.Args = append([]string{"init", "--kind", "project"}, line...)
			if code := j.run(); code != exit.Done || j.file(agentLockPath) != lock || j.file(pinPath) != pin {
				t.Errorf("exit %d, want the lock made and the pin as it was\n%s\n%s", code, j.file(agentLockPath), j.told())
			}
		})
	}
}
