package root

import (
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestInitsLineToApplyIsNotGivenWithAListedName: each plan of init that is
// shown and not applied ends on the line that applies it, and on the command's
// help where that line holds a listed name, a word of its own or a part of
// one. With a list that cannot be read there is no plan.
//
// Risk: init hands a person a line with the name in it, or with the mask they
// would type. Planted, in each of the four plans: its words not given to the
// form.
func TestInitsLineToApplyIsNotGivenWithAListedName(t *testing.T) {
	t.Parallel()
	_, hash := releasedInit(t, nil)
	for name, c := range map[string]struct {
		made func(t *testing.T) *journalProcess
		line string // the start of the line to apply
		word string // a word of it
	}{
		"a rulebook": {func(t *testing.T) *journalProcess {
			t.Helper()
			return initProcess(t, map[string]string{"a.txt": "x"}, "--kind", "rulebook", "--name", "demo", "--owner", "team-a")
		}, "gragas init --kind rulebook --name demo --owner team-a", "team-a"},
		"a project": {func(t *testing.T) *journalProcess {
			t.Helper()
			j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--content-hash", hash, "--tags", "part:base")
			return j
		}, "gragas init --kind project --content-hash " + hash, "base"},
		"a project, its hash not given": {func(t *testing.T) *journalProcess {
			t.Helper()
			j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base")
			return j
		}, "gragas init --kind project --content-hash " + hash, hash},
		"a harness in": {func(t *testing.T) *journalProcess {
			t.Helper()
			return withHarness(t, nil, "--agents", "helper")
		}, "gragas init --kind project --agents helper --apply", "helper"},
		"a harness out": {func(t *testing.T) *journalProcess {
			t.Helper()
			return optedIn(t, "--no-agents", "helper")
		}, "gragas init --kind project --no-agents helper --apply --confirm helper", "helper"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ran := func(list string) (int, string) {
				j := c.made(t)
				if list != "" {
					j.p.Config.NamesFile = filepath.Join(testenv.TempDir(t), "names")
					j.sc.out.SeedOutside(j.p.Config.NamesFile, list)
				}
				code := j.run()
				return code, j.told() + sayOf(j)
			}
			for under, l := range map[string]struct {
				list  string
				given bool
			}{
				"no list": {"", true}, "another name": {"^zorbquux$\n", true},
				"the word": {"^" + c.word + "$\n", false}, "the word, anywhere": {c.word + "\n", false},
			} {
				code, said := ran(l.list)
				if code == exit.Done || strings.Contains(said, c.line) != l.given || strings.Contains(said, "is not given\ngragas help init") == l.given {
					t.Errorf("under %s: exit %d; want the line given %v\n%s", under, code, l.given, said)
				}
			}
			if code, said := ran("(\n"); code != codeOf(model.NotReady) || !strings.Contains(said, "the names file") || strings.Contains(said, c.line) {
				t.Errorf("a list that cannot be read: exit %d\n%s", code, said)
			}
		})
	}
}

// TestInitsRefusalOfAReleaseHidesAListedName: a release init refuses is said
// with its rulebook masked where the list holds that name as a word of its own,
// in the advice too, which keeps its other words.
//
// Risk: a refusal says the rulebook an anchored line of the list holds, or its
// way on is lost with the name.
func TestInitsRefusalOfAReleaseHidesAListedName(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tree       map[string]string
		args       []string
		says, next string
	}{
		"another hash given": {nil, []string{"--content-hash", "t2:" + strings.Repeat("0", 64)},
			"hash-mismatch", "ask the maintainer of %s for the content hash of release 1.0.0, and give that one with --content-hash"},
		"a plugin that is not its own": {map[string]string{"plugins/standin/1.0.0/plugin.json": "{}\n"}, nil,
			"release 1.0.0 of %s: ", "ask the maintainer of %s to mend release 1.0.0, or name another one with --version"},
	} {
		for under, l := range map[string]struct{ list, book string }{
			"no list": {"", "demo"}, "another name": {"^zorbquux$\n", "demo"}, "the rulebook": {"^demo$\n", "<name>"},
		} {
			t.Run(name+", "+under, func(t *testing.T) {
				t.Parallel()
				j, _ := releasedInit(t, c.tree, append([]string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply"}, c.args...)...)
				if l.list != "" {
					j.p.Config.NamesFile = filepath.Join(testenv.TempDir(t), "names")
					j.sc.out.SeedOutside(j.p.Config.NamesFile, l.list)
				}
				code := j.run()
				said := j.told() + sayOf(j)
				for _, want := range []string{c.says, c.next} {
					if want = strings.ReplaceAll(want, "%s", l.book); code != codeOf(model.Refused) || !strings.Contains(said, want) || strings.Contains(said, "--help") {
						t.Errorf("exit %d, does not say %q, or gives the help\n%s", code, want, said)
					}
				}
				if l.book != "demo" && strings.Contains(strings.ReplaceAll(said, lineFrom, ""), "demo") {
					t.Errorf("says the rulebook's name\n%s", said)
				}
			})
		}
	}
}
