package root

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// ranWithout is how the line on tools that ran without the block begins.
const ranWithout = "Ran without the network block, with your account's own rights: "

// TestARunSaysOnceWhichToolsRanWithoutTheBlock: with the sandbox netblock, a
// prove whose tool ran at the isolated level twice says so in one line on the
// screen, and in ran_without_block under --json, both naming that tool alone.
// With the setting at none, with nothing run, and with every run behind the
// block, neither is there.
//
// Risk: a person who switched the block on takes it that every tool ran behind
// it; or the line says it of a tool that did.
func TestARunSaysOnceWhichToolsRanWithoutTheBlock(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		sandbox string
		args    []string
		want    []string
		started bool
	}{
		"the block on, a run at isolated":     {"netblock", []string{"--apply"}, []string{"lint-a"}, true},
		"the block on, every run behind it":   {"netblock", []string{"--apply", "--level", "sandboxed"}, nil, true},
		"the block on, a dry run":             {"netblock", nil, nil, false},
		"the block off, a run at isolated":    {"none", []string{"--apply"}, nil, true},
		"the block off, a run behind a block": {"none", []string{"--apply", "--level", "sandboxed"}, nil, true},
	} {
		for _, asJSON := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", --json"}[asJSON], func(t *testing.T) {
				t.Parallel()
				args := slices.Clone(c.args)
				if asJSON {
					args = append(args, "--json")
				}
				r := proving(t, args...)
				r.p.Config.Settings.Sandbox = c.sandbox
				code := r.run()
				if _, wrote := r.sc.out.File(r.root, "proof/grid.json"); wrote != c.started {
					t.Fatalf("exit %d, the grid written: %v, want %v\n%s", code, wrote, c.started, r.told())
				}
				screen := inOneLine(r.told())
				if asJSON {
					var doc struct {
						Ran []string `json:"ran_without_block"`
					}
					if err := json.Unmarshal([]byte(r.out.String()), &doc); err != nil {
						t.Fatalf("not one document: %v\n%s", err, r.out.String())
					}
					if !slices.Equal(doc.Ran, c.want) || strings.Contains(r.out.String(), "ran_without_block") != (len(c.want) > 0) {
						t.Errorf("ran_without_block is %q, want %q\n%.400s", doc.Ran, c.want, r.out.String())
					}
					if strings.Contains(screen, ranWithout) {
						t.Errorf("the line is drawn beside the document:\n%s", screen)
					}
					return
				}
				lines := 0
				if len(c.want) > 0 {
					lines = 1
				}
				if strings.Count(screen, ranWithout) != lines || lines == 1 && !strings.Contains(screen, ranWithout+strings.Join(c.want, ", ")+".") {
					t.Errorf("want the line %d times, naming %q:\n%s", lines, c.want, screen)
				}
			})
		}
	}
}

// TestAListedToolIsHiddenWhereItRanWithoutTheBlock: a tool whose name is
// listed is <name> in the line and in the member.
//
// Risk: the one line made after the mask says a private tool's name.
func TestAListedToolIsHiddenWhereItRanWithoutTheBlock(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--apply"}, ranWithout + "<name>."},
		{[]string{"--apply", "--json"}, `"ran_without_block": ["<name>"]`},
	} {
		r := proving(t, c.args...)
		r.p.Config.Settings.Sandbox = "netblock"
		code, said := saidIn(t, r, "lint-a\n")
		if code != codeOf(model.Findings) || !strings.Contains(inOneLine(said), c.want) || strings.Contains(said, "lint-a") {
			t.Errorf("%q ends %d, want %q said and the name nowhere:\n%s", c.args, code, c.want, said)
		}
	}
}

// TestAQuietRunSaysInItsDocumentWhatRanWithoutTheBlock: a run that says only
// why it isn't done has no line of it on the screen, and its document has the
// member.
//
// Risk: the one place left to read it from says nothing.
func TestAQuietRunSaysInItsDocumentWhatRanWithoutTheBlock(t *testing.T) {
	t.Parallel()
	j := newJournal(t, nil, "check")
	s := &session{p: j.p, json: true, quiet: true, unblocked: func() []string { return []string{"lint-a"} }}
	var out strings.Builder
	s.p.Stdout = &out
	s.document(model.QueryDoc{Command: "check", Word: string(model.Findings)})
	s.end(ending{word: model.Findings, what: "one finding", next: "gragas check"})
	if !strings.Contains(out.String(), `"ran_without_block": ["lint-a"]`) || strings.Contains(j.told(), ranWithout) {
		t.Errorf("the document is %s\nand the screen %s", out.String(), j.told())
	}
}

// TestWithNoNamesListToReadARunSaysThatSomeToolsRanUnblocked: where the names
// list cannot be read, the screen and the document say that some tools ran
// without the block and name none; with none that did, neither says it.
//
// Risk: the run is silent about it, or shows a name the list may hold.
func TestWithNoNamesListToReadARunSaysThatSomeToolsRanUnblocked(t *testing.T) {
	t.Parallel()
	for name, ran := range map[string][]string{"a tool that ran": {"lint-a"}, "no tool that ran": nil} {
		for _, asJSON := range []bool{false, true} {
			j := newJournal(t, nil, "check")
			j.sc.out.SeedOutside(namesAt(), "(\n")
			j.p.Config.NamesFile = namesAt()
			var out strings.Builder
			j.p.Stdout = &out
			s := &session{p: j.p, json: asJSON, unblocked: func() []string { return ran }}
			if asJSON {
				s.document(model.QueryDoc{Command: "check", Word: string(model.Findings)})
			}
			s.end(ending{word: model.Findings, what: "one finding", next: "gragas check"})
			said := inOneLine(out.String() + j.told())
			if strings.Contains(said, someUnblocked) != (ran != nil) || strings.Contains(said, "lint-a") {
				t.Errorf("%s, --json %t:\n%s", name, asJSON, said)
			}
		}
	}
}
