package root

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// kindsInit is releasedInit over a release that states the kinds go and library.
func kindsInit(t *testing.T, args ...string) *journalProcess {
	t.Helper()
	j, _ := releasedInit(t, kindsTree(t), args...)
	return j
}

// kindsTree is what such a release holds beside releasedInit's own.
func kindsTree(t *testing.T) map[string]string {
	t.Helper()
	const at = `"layers": [`
	book := demoBundle(t)
	if !strings.Contains(book, at) {
		t.Fatalf("the stand-in's structure no longer holds %q", at)
	}
	book = strings.Replace(book, at, `"kinds": [{"slug": "go", "name": "Go"}, {"slug": "library", "name": "Library"}], `+at, 1)
	return map[string]string{rulebookFile: releaseFile(book)}
}

const (
	declared     = "; it declares kind:go, kind:library, layer:base, layer:stack, part:base, part:std"
	unknownParts = "the rulebook declares no tag part:core" + declared + "; the rulebook declares no tag part:web" + declared
	unknownKinds = "the rulebook declares no tag kind:rust" + declared
)

// TestInitOfAProjectEndsUsageOnANameTheReleaseDoesNotHave: parts and a kind the
// release does not have end init with exit code 2, all in one answer, with and
// without --apply, and nothing is written in the folder. Nothing is asked, at a
// terminal too, as the flags answered.
// Risk: a script with a wrong part that ends done.
func TestInitOfAProjectEndsUsageOnANameTheReleaseDoesNotHave(t *testing.T) {
	t.Parallel()
	args := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:core,part:base,part:web,kind:go,kind:rust"}
	for name, more := range map[string][]string{"the plan": nil, "--apply": {"--apply"}, "--json": {"--json"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := kindsInit(t, append(slices.Clone(args), more...)...)
			var out strings.Builder
			if name == "--json" {
				j.p.Stdout = &out
			}
			code := j.run()
			if said := j.told() + sayOf(j) + out.String(); code != exit.Usage || !strings.Contains(said, unknownParts+"; "+unknownKinds) {
				t.Errorf("exit %d, want %d, saying\n%s; %s\n%s", code, exit.Usage, unknownParts, unknownKinds, said)
			}
			if j.has(pinPath) || j.has(".gragas/lock.json") || j.has(".gragas/history.jsonl") {
				t.Error("the run wrote into the folder")
			}
		})
	}
}

// TestInitAsksAgainForANameTheReleaseDoesNotHave: at a terminal a number that is
// not in the list of parts, or a kind the release does not have, is said, and
// the same question asked again until it is answered; an empty answer gives no
// kind.
// Risk: a person who mistypes starts again from the first question, or is asked
// for ever.
func TestInitAsksAgainForANameTheReleaseDoesNotHave(t *testing.T) {
	t.Parallel()
	given := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0"}
	for name, c := range map[string]struct {
		answers []string
		asked   int // the questions, the yes one of them
		again   int // the question asked twice
		says    string
		tags    string
	}{
		"a number not in the list": {answers: []string{"", "7", "x", "2", "kind:go", "y"}, asked: 6, again: 1, says: "7 is not a number of the list\nx is not", tags: `["part:base","part:std","kind:go"]`},
		"a kind, then another":     {answers: []string{"", "1", "kind:go, kind:rust", "kind:go", "y"}, asked: 5, again: 2, says: unknownKinds, tags: `["part:base","kind:go"]`},
		"a kind, then none":        {answers: []string{"", "1", "kind:rust", "", "y"}, asked: 5, again: 2, says: unknownKinds, tags: `["part:base"]`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := kindsInit(t, slices.Clone(given)...)
			j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: c.answers})
			if code := j.run(); code != exit.Done || j.sc.closing() != model.Done {
				t.Fatalf("exit %d, want the project made\n%s", code, j.told())
			}
			if said := strings.Join(j.sc.out.Said, "\n"); !strings.Contains(said, c.says) {
				t.Errorf("init says\n%s\nwant %q", said, c.says)
			}
			asked := j.sc.out.Asked
			if len(asked) != c.asked || asked[c.again] != asked[c.again+1] {
				t.Errorf("init asked %q, want %d questions, one of them twice", asked, c.asked)
			}
			if pin := j.file(pinPath); !strings.Contains(strings.Join(strings.Fields(pin), ""), `"tags":`+c.tags) {
				t.Errorf("the pin is\n%s\nwant its tags %s", pin, c.tags)
			}
		})
	}
}

// TestInitTakesNoListCutInALogin: an address that holds a login, a comma in it
// or none, given to a list of init in any place, ends the run as a usage error
// that names the flag, and no piece of it is in an answer, a line, a file or the
// run log. Planted failures: the pieces put in the line to apply, one by one, and
// the first of a list judged alone.
func TestInitTakesNoListCutInALogin(t *testing.T) {
	t.Parallel()
	given := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0"}
	for _, flag := range []string{"--tags", "--tools"} {
		for _, typed := range [][]string{
			{flag, "https://someone:made,up@host.example"}, {flag, "go,https://someone:made-up@host.example"},
			{flag, "go, https://someone:made,up@host.example"}, {flag + "=go,https://someone:made-up@host.example,library"},
			{flag, "go", flag, "https://someone:made-up@host.example"}, {flag, `go,"https://someone:made,up@host.example"`},
		} {
			for _, more := range [][]string{nil, {"--apply"}, {"--json"}} {
				args := slices.Concat(given, typed, more)
				if flag != "--tags" {
					args = append(args, "--tags", "part:base")
				}
				j := kindsInit(t, args...)
				var log porttest.Fake
				var out strings.Builder
				j.p.Runs, j.p.Stdout = log.RunLog(), &out
				code := j.run()
				said := j.told() + sayOf(j) + out.String()
				for _, r := range log.Runs {
					said += fmt.Sprintf("\nthe run log: %+v", *r)
				}
				if code != exit.Usage || !strings.Contains(said, flag+" is given an address") || strings.Contains(said, "someone") || strings.Contains(said, "up@host") {
					t.Errorf("%q: exit %d, want %d, naming %s alone:\n%s", args, code, exit.Usage, flag, said)
				}
				if j.has(pinPath) || j.has(".gragas/history.jsonl") {
					t.Errorf("%q wrote into the folder", args)
				}
			}
		}
	}
}
