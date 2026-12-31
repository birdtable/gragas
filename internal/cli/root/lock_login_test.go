package root

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestNoCommandSaysALoginThatStandsAsAPathOfTheLock: the lock names a file by
// a path that reads as a user and a password before a host, with no scheme.
// check over the pin's copy, and check, explain and tools over the lock's copy
// where the pin was bumped past it, end not ready, and upgrade over the lock's
// copy is refused. None says a word of the login, on the screen and under
// --json, with a names list and with none.
//
// Risk: a login pasted into the lock is said in a build's log.
func TestNoCommandSaysALoginThatStandsAsAPathOfTheLock(t *testing.T) {
	t.Parallel()
	const unread = "is not held to the lock, and is not read"
	for name, c := range map[string]struct {
		bumped bool // whether the pin names 1.1.0, past the lock
		args   []string
		ends   int
		says   string
	}{
		"check, the pin's copy lacks it":    {args: []string{"check"}, ends: exit.NotReady, says: unread},
		"check, the lock's copy lacks it":   {bumped: true, args: []string{"check"}, ends: exit.NotReady, says: unread},
		"explain, the lock's copy lacks it": {bumped: true, args: []string{"explain", "std.errors.2"}, ends: exit.NotReady, says: unread},
		"tools, the lock's copy lacks it":   {bumped: true, args: []string{"tools"}, ends: exit.NotReady, says: unread},
		"upgrade, the lock's copy lacks it": {bumped: true, args: []string{"upgrade"}, ends: exit.Refused, says: "is not held to the lock"},
	} {
		for _, list := range []bool{false, true} {
			for _, asJSON := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, list %t, json %t", name, list, asJSON), func(t *testing.T) {
					t.Parallel()
					j := lockWithALogin(t, c.bumped)
					if list {
						j.sc.out.SeedOutside(namesAt(), "elsewhere\n")
						j.p.Config.NamesFile = namesAt()
					}
					before, shown := len(j.told()), len(sayOf(j))
					var out strings.Builder
					j.p.Args, j.p.Stdout = c.args, &out
					if asJSON {
						j.p.Args = append([]string{"--json"}, c.args...)
					}
					code := j.run()
					said := j.told()[before:] + sayOf(j)[shown:] + out.String()
					if code != c.ends || !strings.Contains(said, c.says) {
						t.Errorf("exit %d, want %d and %q:\n%s", code, c.ends, c.says, said)
					}
					for _, part := range []string{"zq12pw", "someone", "host.example"} {
						if strings.Contains(said, part) {
							t.Errorf("%q of the login is said:\n%s", part, said)
						}
					}
				})
			}
		}
	}
}

// lockWithALogin is a project whose lock names its first file by a login, the
// pin bumped past the lock or not. No copy holds that file.
func lockWithALogin(t *testing.T, bumped bool) *journalProcess {
	t.Helper()
	const lock, login = ".gragas/lock.json", "someone:zq12pw@host.example"
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	pin, text, w := j.file(pinPath), j.file(lock), j.sc.out
	got, err := w.Ports().Medium.Held(t.Context(), lineFrom, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	files := lockedFiles(t, w, got.Root, text)
	if bumped {
		w.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", files)
		if _, err := w.Ports().Medium.Release(t.Context(), lineFrom, "1.1.0"); err != nil {
			t.Fatal(err)
		}
		at := pin
		if pin = strings.Replace(at, `"version": "1.0.0"`, `"version": "1.1.0"`, 1); pin == at {
			t.Fatalf("the pin's version was not found in it:\n%s", pin)
		}
	}
	var record model.LockRecord
	if err := json.Unmarshal([]byte(text), &record); err != nil {
		t.Fatal(err)
	}
	named := strings.Replace(text, `"`+record.First().Files[0].Path+`"`, `"`+login+`"`, 1)
	if named == text {
		t.Fatalf("the lock's first path was not found in it:\n%s", text)
	}
	w.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: pin, lock: named})
	return j
}
