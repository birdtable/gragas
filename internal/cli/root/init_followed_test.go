package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/exit"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestInitTakesTheNewestReleaseThisGragasFollows: with no --version, init over
// a source whose newest release asks for a newer gragas plans the newest one
// this build follows, and says in one line that a newer one exists.
//
// Risk: a new user's first init stops, though a release they can use is there.
func TestInitTakesTheNewestReleaseThisGragasFollows(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--parts", "base")
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", newerTables())
	code := j.run()
	said := j.told() + sayOf(j)
	const newer = "release 1.1.0 is newer and asks for gragas 9.9.9 or later, so 1.0.0 is taken"
	if code != exit.Declined || strings.Count(said, newer) != 1 || !strings.Contains(said, "--version 1.0.0") {
		t.Errorf("exit %d, want %d, %q once and --version 1.0.0\n%s", code, exit.Declined, newer, said)
	}
}

// TestInitStaysOnTheReleaseNamed: a content hash names one release, and where
// no release can be followed there is none to take: init ends not ready on the
// gragas the newest one asks for.
//
// Risk: a release is taken that nobody named, or the person is told to install
// a gragas that reads an older release only.
func TestInitStaysOnTheReleaseNamed(t *testing.T) {
	t.Parallel()
	older := map[string]string{"rulebook.json": `{"contract":3,"made_up":true,"min_engine":"8.8.8","name":"demo","version":"0.9.0"}` + "\n"}
	for name, c := range map[string]struct {
		args []string
		all  bool // no release can be followed
	}{
		"a hash given":   {args: []string{"--content-hash", porttest.TreeSum(newerTables())}},
		"every one asks": {all: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := append([]string{"--rulebook", "demo", "--from", lineFrom, "--parts", "base"}, c.args...)
			var j *journalProcess
			if c.all {
				j = initProcess(t, nil, append([]string{"--kind", "project"}, args...)...)
				j.sc.out.SeedAnnotatedRelease(lineFrom, "v0.9.0", "demo", older)
				j.sc.out.CommitTip(lineFrom, "withdrawn.json", `{"format":1,"withdrawn":[]}`)
				j.p.Config.CacheDir = "/cache"
				j.sc.out.Seed(config.ReleasesDir(j.p.Config.CacheDir), nil)
				j.p.Contract = j.p.World.Schema
			} else {
				j, _ = releasedInit(t, nil, args...)
			}
			j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", newerTables())
			code := j.run()
			said := j.told() + sayOf(j)
			if code != exit.NotReady || !strings.Contains(said, "install gragas 9.9.9 or later") || strings.Contains(said, "is taken") {
				t.Errorf("exit %d, want %d and the newest one's gragas\n%s", code, exit.NotReady, said)
			}
		})
	}
}

// TestInitThatAsksForTheRulebookFollowsToo: at a terminal, with the rulebook's
// name answered and not given by flag, init takes the same release.
//
// Risk: a person who is asked stops where the flags would have gone on.
func TestInitThatAsksForTheRulebookFollowsToo(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil, "--from", lineFrom, "--parts", "base", "--kinds", "go")
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", newerTables())
	j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"demo", "", ""}})
	code := j.run()
	said := j.told() + sayOf(j)
	if !strings.Contains(said, "so 1.0.0 is taken") || !strings.Contains(said, "--version 1.0.0") {
		t.Errorf("exit %d, asked %q\n%s", code, j.sc.out.Asked, said)
	}
}

// TestInitStepsDownFromTheListsVersionAlone: with the rulebook's name and the
// source answered at a terminal, no version was chosen from a list, and none is
// swapped: init reads the one the person names.
//
// Risk: init calls the default version newer than one above it, and says it
// follows that one.
func TestInitStepsDownFromTheListsVersionAlone(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil, "--parts", "base", "--kinds", "go")
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.0.0", "demo", newerTables())
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{rulebookFile: releaseFile(demoBundle(t))})
	j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"demo", lineFrom, "1.0.0", ""}})
	code := j.run()
	said := j.told() + sayOf(j)
	if code != exit.NotReady || !strings.Contains(said, "install gragas 9.9.9 or later") || strings.Contains(said, "is newer") {
		t.Errorf("exit %d, want %d and the default's gragas, asked %q\n%s", code, exit.NotReady, j.sc.out.Asked, said)
	}
}
