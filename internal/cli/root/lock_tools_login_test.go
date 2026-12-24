package root

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestCheckSaysNoLoginThatStandsInTheToolsOfTheLock: two of the tool files the
// lock names stand as a login each. check names both files that are not the
// lock's, each in a finding of its own, and says no word of a login, on the
// screen, under --json and under --sarif, with a names list and with none.
//
// Risk: a login pasted into the lock's tools is said in a build's log, in the
// finding's key, its place or its message.
func TestCheckSaysNoLoginThatStandsInTheToolsOfTheLock(t *testing.T) {
	t.Parallel()
	for how, flag := range map[string]string{"screen": "", "json": "--json", "sarif": "--sarif"} {
		for _, list := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, list %t", how, list), func(t *testing.T) {
				t.Parallel()
				j := toolsWithLogins(t)
				if list {
					j.sc.out.SeedOutside(namesAt(), "elsewhere\n")
					j.p.Config.NamesFile = namesAt()
				}
				before, shown := len(j.told()), len(sayOf(j))
				var out strings.Builder
				j.p.Args, j.p.Stdout = []string{"check"}, &out
				if flag != "" {
					j.p.Args = []string{"check", flag}
				}
				code := j.run()
				screen, answer := sayOf(j)[shown:], out.String()
				said := j.told()[before:] + screen + answer
				if flag == "" {
					answer = screen
				}
				if code != exit.Findings || strings.Count(answer, "the installed file ") != 2 {
					t.Errorf("exit %d, want findings on an installed file that differs, and a finding for each of the two files:\n%s", code, said)
				}
				for _, part := range []string{"zq12pw", "zq34pw", "someone", "host.example"} {
					if strings.Contains(said, part) {
						t.Errorf("%q of a login is said:\n%s", part, said)
					}
				}
			})
		}
	}
}

// toolsWithLogins is a project whose lock names two tool files by a login each.
func toolsWithLogins(t *testing.T) *journalProcess {
	t.Helper()
	const lock, none = ".gragas/lock.json", `"tools":[]`
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	tool := func(path, digit string) string {
		return `{"digest":"sha256:` + strings.Repeat(digit, 64) + `","path":"` + path + `"}`
	}
	text := j.file(lock)
	named := strings.Replace(text, none, `"tools":[`+tool("dir/someone:zq34pw@host.example", "a")+","+tool("someone:zq12pw@host.example/r", "b")+"]", 1)
	if named == text {
		t.Fatalf("the lock has no empty list of tools:\n%s", text)
	}
	j.sc.out.Seed("/", map[string]string{})
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), lock: named})
	return j
}
