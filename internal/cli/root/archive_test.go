package root

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// demoMap is the rule map of the rulebook example toward demo.
const demoMap = "rulemap/demo.json"

// demoFrom is where the rule map says demo's releases come from: an address
// without the word example, the name of this rulebook, which a names list of
// these tests holds.
const demoFrom = "https://forge.test/demo.git"

// archivable is the rulebook example with a whole rule map toward release 1.0.0
// of demo, which the releases cache holds, asked to archive itself in favour of
// demo.
func archivable(t *testing.T, more ...string) *journalProcess {
	t.Helper()
	j := unfetched(t)
	// an archive that is not confirmed fetches the successor and writes nothing
	j.p.Args = []string{"archive", "demo", "--apply"}
	if code := j.run(); code != exit.Declined {
		t.Fatalf("the archive that fetches ends %d\n%s", code, j.told())
	}
	// what that run showed is no part of the run a test looks at
	j.sc.out.Said, j.sc.out.Shown, j.sc.diag.Said = nil, nil, nil
	j.p.Args = append([]string{"archive", "demo"}, more...)
	return j
}

// unfetched is archivable's rulebook with no release in the cache.
func unfetched(t *testing.T, more ...string) *journalProcess {
	t.Helper()
	j, _ := releasedInit(t, nil)
	hash := j.sc.out.SeedAnnotatedRelease(demoFrom, "v1.0.0", "demo", map[string]string{rulebookFile: releaseFile(demoBundle(t))})
	j.sc.out.CommitTip(demoFrom, "withdrawn.json", `{"format":1,"withdrawn":[]}`)
	book := statedBook()
	book.Rules[0].Status = model.Active
	files := bookTables("", book)
	files[demoMap] = fmt.Sprintf(`{"format":3,"toward":"demo","version":"1.0.0","source":%q,"fingerprint":%q,`, demoFrom, hash) +
		`"rows":[{"left":"go.errors.1","mark":"none","reason":"demo has none"}]}` + "\n"
	w := j.sc.out
	w.ReadTables(coreapi.LoadQueries())
	w.SeedSchemas("v3/rulemap.schema.json", "v3/exclusions.schema.json")
	w.Seed(".", files)
	j.p.Args = append([]string{"archive", "demo"}, more...)
	return j
}

// TestAnArchiveIsWrittenOnlyWhenThisRulebookIsNamed: without --apply, and with
// it but without --confirm naming this rulebook, an archive ends declined and
// writes no file; the line the plan ends on names this rulebook, and that line
// writes the archive and says what comes next.
//
// Risk: --apply alone archives a rulebook for good, the successor's name does,
// or the line to paste does not work.
func TestAnArchiveIsWrittenOnlyWhenThisRulebookIsNamed(t *testing.T) {
	t.Parallel()
	j := archivable(t)
	was := folderFiles(t, j)
	for _, c := range []struct {
		more []string
		says string
	}{
		{[]string{"--apply"}, "--confirm did not name the rulebook example: nothing was changed"},
		{[]string{"--apply", "--confirm", "demo"}, "--confirm named demo, not the rulebook example: nothing was changed"},
		{nil, "with the successor demo"},
	} {
		j.p.Args = slices.Concat([]string{"archive", "demo"}, c.more)
		if code := j.run(); code != exit.Declined || !strings.Contains(inOneLine(j.told()), c.says) {
			t.Fatalf("%q ends %d, want it declined saying %q\n%s", c.more, code, c.says, j.told())
		}
		if now := folderFiles(t, j); !maps.Equal(now, was) {
			t.Fatalf("%q wrote in the rulebook:\n%v\nwant\n%v", c.more, now, was)
		}
	}
	next := lastNext(t, j)
	if len(next) != 1 {
		t.Fatalf("the plan ends on %q, want one line", next)
	}
	line, err := splitLine(strings.TrimPrefix(next[0], "gragas "))
	if err != nil || !slices.Equal(line, []string{"archive", "demo", "--confirm", "example", "--apply"}) {
		t.Fatalf("the line to apply is %q, %v", next[0], err)
	}
	j.p.Args = line
	if code := j.run(); code != exit.Done || !strings.Contains(j.file("withdrawn.json"), `"successor": "demo"`) || !slices.Equal(lastNext(t, j), []string{"gragas release --help"}) {
		t.Fatalf("the line ends %d on %q\n%s\n%s", code, lastNext(t, j), j.told(), j.file("withdrawn.json"))
	}
}

// TestAnArchiveWhoseSuccessorIsNotFetchedNamesNoConfirm: without --apply the
// archive ends not ready on the line that fetches the successor, and that line
// does not confirm: run, it shows the plan and ends declined.
//
// Risk: a line pasted to fetch a release archives the rulebook for good, its
// plan never read.
func TestAnArchiveWhoseSuccessorIsNotFetchedNamesNoConfirm(t *testing.T) {
	t.Parallel()
	j := unfetched(t)
	if code := j.run(); code != exit.NotReady || !slices.Equal(lastNext(t, j), []string{"gragas archive demo --apply"}) {
		t.Fatalf("ends %d on %q, want it not ready on the line that fetches\n%s", code, lastNext(t, j), j.told())
	}
	j.p.Args = []string{"archive", "demo", "--apply"}
	if code := j.run(); code != exit.Declined || !strings.Contains(j.told(), "with the successor demo") || j.has("withdrawn.json") {
		t.Fatalf("the line ends %d, want the plan declined\n%s", code, j.told())
	}
}

// TestAnArchiveAtATerminalAsksForThisRulebook: after the yes this rulebook's
// name is typed: it archives the rulebook, another one or none leaves each file
// as it was.
//
// Risk: a yes alone, or the successor typed, archives a rulebook.
func TestAnArchiveAtATerminalAsksForThisRulebook(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		typed string
		want  int
	}{
		"this rulebook's name":  {"example", exit.Done},
		"the successor's name":  {"demo", exit.Declined},
		"nothing but the enter": {"", exit.Declined},
	} {
		j := archivable(t)
		was := folderFiles(t, j)
		j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"yes", c.typed}})
		if code := j.run(); code != c.want {
			t.Errorf("%s: ends %d, want %d\n%s", name, code, c.want, j.told())
		}
		if now := folderFiles(t, j); maps.Equal(now, was) != (c.want == exit.Declined) {
			t.Errorf("%s: left the rulebook's files as %v", name, now)
		}
	}
}

// TestAnArchiveRefusedIsInTheRunLog: an archive with no rule map, and one of a
// folder whose rulebook does not read, write no file and are in the run's record
// with their word, though the yes was given.
//
// Risk: a refusal nobody can look up later, or a rulebook with no name read
// archived without one.
func TestAnArchiveRefusedIsInTheRunLog(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		file, text, says string
		word             model.Word
	}{
		"no map":        {demoMap, "", demoMap + " is not there", model.Refused},
		"no rulebook":   {"rulebook.json", "{\n", "load the book", model.Failed},
		"a row to none": {demoMap, `"rows":[{"left":"go.errors.1","arrived":"std.errors.99","mark":"same","reason":"x"}]}` + "\n", "std.errors.99", model.Refused},
	} {
		j := archivable(t, "--apply", "--confirm", "example")
		files := folderFiles(t, j)
		// a faulty row stands under the map's own head, which names demo's release
		head, _, _ := strings.Cut(files[c.file], `"rows":`)
		if c.file != demoMap {
			head = ""
		}
		files[c.file] = head + c.text
		if c.text == "" {
			delete(files, c.file)
		}
		j.sc.out.Seed(".", files)
		was := folderFiles(t, j)
		var log porttest.Fake
		j.p.Runs = log.RunLog()
		if code := j.run(); code == exit.Done || j.sc.closing() != c.word || !strings.Contains(inOneLine(j.told()), c.says) {
			t.Errorf("%s: ends %d, want it %s saying %q\n%s", name, code, c.word, c.says, j.told())
		}
		if len(log.Runs) != 1 || log.Runs[0].Word != string(c.word) || log.Runs[0].What == "" {
			t.Errorf("%s: the run log holds %+v, want one %s run", name, log.Runs, c.word)
		}
		if now := folderFiles(t, j); !maps.Equal(now, was) {
			t.Errorf("%s: wrote in the rulebook:\n%v", name, now)
		}
	}
}

// TestAnArchiveHidesAListedNameOnTheScreen: where the names list holds this
// rulebook's name neither the plan nor the answer shows it, on the screen and
// under --json; where it holds the successor's, the rule map that names it is
// refused, and the refusal hides it too.
//
// Risk: a private name in the log of the job that archives a rulebook.
func TestAnArchiveHidesAListedNameOnTheScreen(t *testing.T) {
	t.Parallel()
	for listed, confirmed := range map[string]int{"example": exit.Done, "demo": exit.Refused} {
		for _, more := range [][]string{nil, {"--json"}, {"--apply"}, {"--apply", "--confirm", "example"}, {"--apply", "--confirm", "example", "--json"}} {
			j := archivable(t, more...)
			under(j, listed+"\n")
			code := j.run()
			if said := j.told() + sayOf(j); strings.Contains(said, listed) {
				t.Errorf("%s listed, %q ends %d and shows it:\n%s", listed, more, code, said)
			}
			if slices.Contains(more, "example") && code != confirmed {
				t.Errorf("%s listed, %q ends %d, want %d\n%s", listed, more, code, confirmed, j.told())
			}
		}
	}
}
