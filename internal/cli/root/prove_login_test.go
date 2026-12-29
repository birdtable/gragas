package root

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAProveNamesAnEntryWithoutItsLogin: prove, planned and run, on the screen
// and in the document, names a binding whose key holds a login with the login
// hidden, and one whose key names a package by its version as it is. The path of
// a pair that holds a login is in no word of the run.
//
// Risk: a password of a rule file in a build's log.
func TestAProveNamesAnEntryWithoutItsLogin(t *testing.T) {
	t.Parallel()
	for _, mode := range modes() {
		for name, c := range map[string]struct{ key, path, want string }{
			"a login in the key":              {"from someone:zq12pw@host.example", "errors.go", "lint-a source: from (not shown: it may hold a login)"},
			"a login in the path of the pair": {"wrap-errors", "someone:zq12pw@host.example/errors.go", "lint-a"},
			"a package and its version":       {"no import of lint-b@1.2.3", "errors.go", "source: no import of lint-b@1.2.3"},
		} {
			t.Run(strings.Join(append(slices.Clone(mode), name), " "), func(t *testing.T) {
				t.Parallel()
				r := provingRules(t, strings.NewReplacer(`"entry":"wrap-errors"`, `"entry":"`+c.key+`"`, `"pair_path":"errors.go"`, `"pair_path":"`+c.path+`"`), mode...)
				_, said := saidIn(t, r, "elsewhere\n")
				if strings.Contains(said, "zq12pw") || !strings.Contains(said, c.want) {
					t.Errorf("want %q and no password:\n%s", c.want, said)
				}
			})
		}
	}
}

// TestAProvesNotesSayNoLogin: the note of a raised example and of a tool not
// run, and the document's lists of those tools, hold no login. Two examples
// whose paths are both hidden stay two notes, one path told twice stays one,
// and a tool's reason is found by its name as it is.
//
// Risk: a password in a note, or an example nobody is told of.
func TestAProvesNotesSayNoLogin(t *testing.T) {
	t.Parallel()
	const tool = "someone:zq12pw@host.example"
	at := func(user string) coreapi.ProveCase {
		return coreapi.ProveCase{Tool: "lint-a", Raised: "docs/" + user + ":zq12pw@host.example/lint.config.go"}
	}
	got := coreapi.Proved{Planned: []coreapi.ProveCase{at("someone"), at("another"), at("someone"), {Tool: "lint-a", Raised: "lint-b@1.2.3/lint.config.go"}},
		Unserved: []string{"lint-b", tool}, Unversioned: []string{tool}, Missing: map[string]string{"lint-b": "lint-b is not found"}}
	s := &session{p: newJournal(t, nil, "prove").p}
	var said []string
	for _, b := range s.proveLead(model.ProveRequest{}, got) {
		said = append(said, b.(model.Note).Text)
	}
	if len(said) != 5 || !strings.Contains(said[2], "at lint-b@1.2.3/lint.config.go has") {
		t.Fatalf("the notes are %q, want three raised examples, the last by its path, and two tools", said)
	}
	if last := said[4]; !strings.Contains(last, "needs a sandbox to find") {
		t.Errorf("the tool's own reason is not said: %q", last)
	}
	report := s.proveReport(got)
	said = append(said, report.Unserved...)
	for _, u := range report.NotRun {
		said = append(said, u.Tool, u.Reason)
	}
	if all := strings.Join(said, "\n"); len(said) != 11 || strings.Contains(all, "zq12pw") || !strings.Contains(all, "lint-b is not found") {
		t.Errorf("a login is said, or a word is lost:\n%s", all)
	}
	if got.Unserved[1] != tool {
		t.Errorf("the run's own list was changed: %q", got.Unserved)
	}
}

// TestAReleaseThatCannotBeReadIsSaidWithoutItsLogin: where the picker of parts
// has no release to list, why it could not be read is said with the login
// hidden, with a names list and with none, and the parts are asked for.
//
// Risk: the password of a rulebook's address on a person's screen.
func TestAReleaseThatCannotBeReadIsSaidWithoutItsLogin(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ list, why string }{
		"a login under no list":     {"", loginSaid},
		"a login under a list":      {"elsewhere\n", loginSaid},
		"a package and its version": {"elsewhere\n", "no release lint-b@1.2.3"},
	} {
		j := newJournal(t, nil, "init")
		j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"core"}})
		if c.list != "" {
			j.sc.out.SeedOutside("/names", c.list)
			j.p.Config.NamesFile = "/names"
		}
		s, cmd := &session{p: j.p}, &cobra.Command{Use: "init"}
		cmd.Flags().StringSlice("parts", nil, "the parts to follow")
		parts := s.askParts(t.Context(), cmd, initFlags{}, func(initFlags, []string) (coreapi.ProjectChoices, error) {
			return coreapi.ProjectChoices{}, errors.New(c.why)
		})
		told := strings.Join(j.sc.out.Said, "\n") + j.told()
		want := c.why
		if c.why == loginSaid {
			want = "it may hold a login"
		}
		if !slices.Equal(parts, []string{"core"}) || strings.Contains(told, "zq12pw") || !strings.Contains(told, "could not be read") || !strings.Contains(told, want) {
			t.Errorf("%s: parts %q, want core, and %q with no password:\n%s", name, parts, want, told)
		}
	}
}

// TestAToolNotRunIsSaidWithItsOwnReason: each tool that is not run is said with
// the reason that is its own, on the screen and in the document. The name of one
// that holds a login is hidden there, in the reason too, and every line of a
// plain tool stands as it is.
//
// Risk: a reason looked for by a hidden name is another tool's, or none.
func TestAToolNotRunIsSaidWithItsOwnReason(t *testing.T) {
	t.Parallel()
	const gone, old = "someone:zq12pw@host.example", "another:zq12pw@host.example"
	const kept = "its cells are kept as they stand: "
	const unfound = "the sandboxed level needs a sandbox to find "
	const untested = "no plugin here runs it at a tested version, so its cells are kept as they stand"
	const hid = "(not shown: it may hold a login)"
	got := coreapi.Proved{
		Unserved:    []string{gone, old, "lint-b", "lint-c", "lint-d@1.2.3"},
		Unversioned: []string{old, "lint-c"},
		Missing:     map[string]string{gone: gone + " is not found", "lint-b": "lint-b is not found"},
	}
	want := []coreapi.ProofUnrun{
		{Tool: hid, Reason: kept + hid + " is not found"},
		{Tool: hid, Reason: unfound + hid + "'s version, so its cells are kept as they stand"},
		{Tool: "lint-b", Reason: kept + "lint-b is not found"},
		{Tool: "lint-c", Reason: unfound + "lint-c's version, so its cells are kept as they stand"},
		{Tool: "lint-d@1.2.3", Reason: untested},
	}
	for name, list := range map[string]string{"under no list": "", "under a list": "elsewhere\n"} {
		j := newJournal(t, nil, "prove")
		if list != "" {
			j.sc.out.SeedOutside("/names", list)
			j.p.Config.NamesFile = "/names"
		}
		s := &session{p: j.p}
		report := s.proveReport(got)
		if !slices.Equal(report.NotRun, want) {
			t.Errorf("%s: the document lists\n%+v\nwant\n%+v", name, report.NotRun, want)
		}
		var said, lines []string
		for _, b := range s.unserved(got) {
			said = append(said, b.(model.Note).Text)
		}
		for _, u := range want {
			after := ": "
			if u.Tool == hid {
				after = " " // the colon is hidden with the name before it
			}
			lines = append(lines, u.Tool+after+u.Reason)
		}
		if !slices.Equal(said, lines) {
			t.Errorf("%s: the screen says\n%s\nwant\n%s", name, strings.Join(said, "\n"), strings.Join(lines, "\n"))
		}
	}
}
