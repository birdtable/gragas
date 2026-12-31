package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

const secondLineFrom = "https://example.test/second.git"

// twoInit is releasedInit of a source that holds demo, beside a second one
// that holds second, whose rules say something else under the same ids.
func twoInit(t *testing.T, args ...string) *journalProcess {
	t.Helper()
	j, _ := releasedInit(t, nil, args...)
	book := strings.Replace(demoBundle(t), `"name": "demo"`, `"name": "second"`, 1)
	book = strings.ReplaceAll(book, `"statement": "`, `"statement": "Apart. `)
	j.sc.out.SeedAnnotatedRelease(secondLineFrom, "v1.2.0", "second", map[string]string{rulebookFile: releaseFile(book)})
	j.sc.out.CommitTip(secondLineFrom, "withdrawn.json", `{"format":1,"withdrawn":[]}`)
	return j
}

// TestInitOfAProjectOfSeveralRulebooksSaysEachInItsLine: the line a plan of two
// rulebooks ends on names each one's newest version and hash, and typed as it
// is it makes a pin and a lock of both. Over that pin with no lock, init asks
// nothing of the rulebooks and its line makes the lock of both again. Flags
// that do not pair up are refused. Risk: the second rulebook is dropped on the
// way from the command to the files.
func TestInitOfAProjectOfSeveralRulebooksSaysEachInItsLine(t *testing.T) {
	t.Parallel()
	given := []string{"--rulebook", "demo", "--from", lineFrom, "--rulebook", "second", "--from", secondLineFrom, "--tags", "part:base"}
	line := applyLine(t, twoInit(t, given...))
	said := strings.Join(line, " ")
	for flag, n := range map[string]int{"--rulebook ": 2, "--from ": 2, "--version ": 2, "--content-hash ": 2} {
		if got := strings.Count(said, flag); got != n {
			t.Errorf("the line says %s%d times: %q", flag, got, line)
		}
	}
	made := twoInit(t, line...)
	if code := made.run(); code != exit.Done {
		t.Fatalf("the line ends %d\n%s", code, made.told())
	}
	pin := made.file(pinPath)
	for _, want := range []string{`"name": "demo"`, `"name": "second"`, `"version": "1.2.0"`} {
		if !strings.Contains(pin, want) {
			t.Errorf("the pin lacks %s:\n%s", want, pin)
		}
	}
	unlocked := func(args ...string) *journalProcess {
		j := twoInit(t, args...)
		j.sc.out.Seed(".", map[string]string{pinPath: pin})
		return j
	}
	again := applyLine(t, unlocked())
	if slices.Contains(again, "--rulebook") {
		t.Errorf("the line over the pin names the rulebooks: %q", again)
	}
	relocked := unlocked(again...)
	if code := relocked.run(); code != exit.Done || relocked.file(pinPath) != pin || strings.Count(relocked.file(".gragas/lock.json"), `"release"`) != 2 {
		t.Errorf("the line %q ends %d with the lock\n%s\n%s", again, code, relocked.file(".gragas/lock.json"), relocked.told())
	}
	odd := twoInit(t, "--rulebook", "demo", "--rulebook", "second", "--from", lineFrom, "--tags", "part:base")
	if code := odd.run(); code != exit.Usage || odd.has(pinPath) || !strings.Contains(odd.told(), "once for each rulebook") {
		t.Errorf("flags that do not pair up end %d\n%s", code, odd.told())
	}
}

// TestInitOverAPinOfSeveralWithAnUnbuiltReleaseKeepsTheBuiltOne: over a pin of
// two rulebooks, one at a release that is not built, init with no flag names
// both, keeps the built one at its version though its source has a newer one,
// and takes the newest of the other. The line typed makes that pin and a lock
// of both. Risk: the line asks for what the pin already says, moves a built
// rulebook, or is one init refuses.
func TestInitOverAPinOfSeveralWithAnUnbuiltReleaseKeepsTheBuiltOne(t *testing.T) {
	t.Parallel()
	pin := `{"format":1,"rulebooks":[{"name":"demo","source":"` + lineFrom + `","version":"0.8.0"},` +
		`{"name":"second","source":"` + secondLineFrom + `","version":"1.2.0"}],"tags":["part:base"]}`
	j := twoInit(t)
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v0.8.0", "demo", map[string]string{"rulebook.yaml": "format: 3\nname: demo\n"})
	book := strings.ReplaceAll(strings.Replace(demoBundle(t), `"name": "demo"`, `"name": "second"`, 1), `"statement": "`, `"statement": "Apart. `)
	j.sc.out.SeedAnnotatedRelease(secondLineFrom, "v1.3.0", "second", map[string]string{rulebookFile: releaseFile(book)})
	j.sc.out.Seed(".", map[string]string{pinPath: pin})
	line := applyLine(t, j)
	said := strings.Join(line, " ")
	for _, want := range []string{"--version 1.0.0", "--version 1.2.0"} {
		if !strings.Contains(said, want) {
			t.Errorf("the line lacks %q: %q", want, line)
		}
	}
	made := twoInit(t, line...)
	made.sc.out.SeedAnnotatedRelease(lineFrom, "v0.8.0", "demo", map[string]string{"rulebook.yaml": "format: 3\nname: demo\n"})
	made.sc.out.SeedAnnotatedRelease(secondLineFrom, "v1.3.0", "second", map[string]string{rulebookFile: releaseFile(book)})
	made.sc.out.Seed(".", map[string]string{pinPath: pin})
	if code := made.run(); code != exit.Done {
		t.Fatalf("the line %q ends %d\n%s", line, code, made.told())
	}
	held, lock := made.file(pinPath), made.file(".gragas/lock.json")
	for _, want := range []string{`"version":"1.0.0"`, `"version":"1.2.0"`} {
		if !strings.Contains(held, want) {
			t.Errorf("the pin lacks %s:\n%s", want, held)
		}
	}
	if strings.Count(lock, `"release"`) != 2 {
		t.Errorf("the lock does not hold both:\n%s", lock)
	}
}
