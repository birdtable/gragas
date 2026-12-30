package root

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// globexFrom is the source of the rulebook a switch goes to.
const globexFrom = "https://example.test/globex.git"

// switching is a project locked at release 1.0.0 of demo, beside the source of
// globex, whose release 2.0.0 has the hash answered; words are what a switch to
// it is asked with.
func switching(t *testing.T) (j *journalProcess, hash string, words []string) {
	t.Helper()
	j, _ = releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	hash = seedGlobex(t, j)
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json")})
	return j, hash, []string{"switch", "globex", "2.0.0", "--source", globexFrom, "--content-hash", hash}
}

// seedGlobex gives globexFrom its release 2.0.0 of globex, and answers its hash.
func seedGlobex(t *testing.T, j *journalProcess) string {
	t.Helper()
	book := strings.Replace(demoBundle(t), `"version": "0.9.0"`, `"version": "2.0.0"`, 1)
	book = strings.Replace(book, `"name": "demo"`, `"name": "globex"`, 1)
	hash := j.sc.out.SeedAnnotatedRelease(globexFrom, "v2.0.0", "globex", map[string]string{rulebookFile: releaseFile(book)})
	j.sc.out.CommitTip(globexFrom, "withdrawn.json", `{"format":1,"withdrawn":[]}`)
	return hash
}

// TestASwitchIsWrittenOnlyWhenTheRulebookIsNamed: without --apply, and with it
// but without --confirm naming the rulebook, a switch ends declined and writes no
// file of the project; the line the plan ends on names the rulebook, the hash and
// the source, and that line moves the project.
//
// Risk: --apply alone moves a project, or the line to paste does not work.
func TestASwitchIsWrittenOnlyWhenTheRulebookIsNamed(t *testing.T) {
	t.Parallel()
	j, hash, words := switching(t)
	was := folderFiles(t, j)
	const hard = "this moves the project to another rulebook, and --confirm "
	for _, c := range []struct {
		more []string
		says string
	}{
		{[]string{"--apply"}, hard + "did not name the rulebook globex: nothing was changed"},
		{[]string{"--apply", "--confirm", "demo"}, hard + "named demo, not the rulebook globex: nothing was changed"},
		{nil, ""},
	} {
		j.p.Args = slices.Concat(words, c.more)
		if code := j.run(); code != exit.Declined || !strings.Contains(inOneLine(j.told()), c.says) || strings.Contains(j.told(), "cannot be taken back") {
			t.Fatalf("%q ends %d, want it declined saying %q\n%s", c.more, code, c.says, j.told())
		}
		if now := folderFiles(t, j); !maps.Equal(now, was) {
			t.Fatalf("%q wrote in the project:\n%v\nwant\n%v", c.more, now, was)
		}
	}
	next := lastNext(t, j)
	if len(next) != 1 {
		t.Fatalf("the plan ends on %q, want one line", next)
	}
	line, err := splitLine(strings.TrimPrefix(next[0], "gragas "))
	if err != nil || !slices.Contains(line, "--apply") || !slices.Contains(line, "--confirm") || !slices.Contains(line, hash) || !slices.Contains(line, globexFrom) {
		t.Fatalf("the line to apply is %q, %v", next[0], err)
	}
	j.p.Args = line
	if code := j.run(); code != exit.Done || !strings.Contains(j.file(pinPath), `"globex"`) || !strings.Contains(j.file(".gragas/lock.json"), hash) {
		t.Fatalf("the line ends %d\n%s\n%s", code, j.told(), j.file(pinPath))
	}
}

// TestASwitchAtATerminalAsksForTheRulebook: after the yes the rulebook is typed:
// its name moves the project, another one leaves each file as it was.
//
// Risk: a yes alone moves a project.
func TestASwitchAtATerminalAsksForTheRulebook(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		typed string
		want  int
	}{
		"the rulebook": {"globex", exit.Done},
		"another one":  {"demo", exit.Declined},
		"nothing":      {"", exit.Declined},
	} {
		j, _, words := switching(t)
		was := folderFiles(t, j)
		j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"yes", c.typed}})
		j.p.Args = words
		if code := j.run(); code != c.want {
			t.Errorf("%s typed ends %d, want %d\n%s", name, code, c.want, j.told())
		}
		if now := folderFiles(t, j); maps.Equal(now, was) != (c.want == exit.Declined) {
			t.Errorf("%s typed left the project's files as %v", name, now)
		}
	}
}

// TestASwitchRefusedIsInTheRunLog: a switch to the rulebook the project is at,
// and one to a release of another hash, are refused with one step to take, write
// no file, and are in the run's record with that word.
//
// Risk: a refusal nobody can look up later.
func TestASwitchRefusedIsInTheRunLog(t *testing.T) {
	t.Parallel()
	other := "t2:" + strings.Repeat("0", 64)
	for name, c := range map[string]struct {
		args []string
		says string
	}{
		"the same rulebook": {[]string{"switch", "demo", "1.1.0", "--source", lineFrom, "--content-hash", other}, "is an upgrade, not a switch"},
		"another hash":      {[]string{"switch", "globex", "2.0.0", "--source", globexFrom, "--content-hash", other}, other},
	} {
		j, _, _ := switching(t)
		was := folderFiles(t, j)
		var log porttest.Fake
		j.p.Runs = log.RunLog()
		j.p.Args = append(c.args, "--confirm", c.args[1], "--apply")
		if code := j.run(); code != exit.Refused || !strings.Contains(inOneLine(j.told()), c.says) || len(lastNext(t, j)) != 1 {
			t.Errorf("%s: ends %d on %q, want it refused saying %q\n%s", name, code, lastNext(t, j), c.says, j.told())
		}
		if len(log.Runs) != 1 || log.Runs[0].Word != string(model.Refused) || log.Runs[0].What == "" {
			t.Errorf("%s: the run log holds %+v, want one refused run", name, log.Runs)
		}
		if now := folderFiles(t, j); !maps.Equal(now, was) {
			t.Errorf("%s: wrote in the project:\n%v", name, now)
		}
	}
}
