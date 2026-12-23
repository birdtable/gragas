package root

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAWrongLineOfAQueryRepeatsNoLogin: a flag of query given a value it does
// not take, and a flag it does not have, are a usage error that names no login,
// wherever in the word the address stands, in a hook too. A wrong value that
// holds none is shown as typed.
// Risk: the flag library quotes the word, and the login in it, into a log.
func TestAWrongLineOfAQueryRepeatsNoLogin(t *testing.T) {
	t.Parallel()
	run := func(t *testing.T, args []string) string {
		t.Helper()
		j := newJournal(t, nil, args...)
		var log porttest.Fake
		j.p.Runs = log.RunLog()
		var out strings.Builder
		j.p.Stdout = &out
		j.p.History = func(string) (port.History, error) { return nil, errors.New("no git here") }
		j.run()
		all := j.told() + sayOf(j) + out.String()
		for _, r := range log.Runs {
			all += fmt.Sprintf("%+v", *r)
		}
		return all
	}
	takes := map[string]string{
		"--size-guard": "--size-guard takes a whole number",
		"--offset":     "--offset takes a whole number",
		"--hook":       "--hook takes true or false",
		"--all":        "--all takes true or false",
		"--json":       "--json takes true or false",
		"--plain":      "--plain takes true or false",
		"--no-color":   "--no-color takes true or false",
		"--accessible": "--accessible takes true or false",
	}
	type line struct {
		words []string
		want  string
	}
	const unknown = "an argument is not understood"
	var lines []line
	for _, value := range []string{"at " + typedLogin, "x," + typedLogin, "at https://someone:12/" + typedPassword + "@host.example"} {
		for _, word := range []string{"--at ", "-at ", "--x,", "---", "--="} {
			lines = append(lines, line{[]string{word + value}, unknown})
		}
		for flag, want := range takes {
			lines = append(lines, line{[]string{flag + "=" + value}, want})
			if flag == "--size-guard" || flag == "--offset" {
				lines = append(lines, line{[]string{flag, value}, want})
			}
		}
	}
	for _, l := range lines {
		for _, form := range [][]string{nil, {"--hook"}} {
			args := slices.Concat([]string{"query", "SELECT 1"}, l.words, form)
			if all := run(t, args); strings.Contains(all, typedPassword) || !strings.Contains(all, l.want) {
				t.Errorf("%q: want it to say %q and no login:\n%s", args, l.want, all)
			}
		}
	}
	// a flag's own word, which the sentence about the next word would name
	for _, word := range []string{"--at " + typedLogin, "--at " + typedLogin + "=https://a:b@c.example"} {
		args := []string{"query", "SELECT 1", word}
		if word == "--at "+typedLogin {
			args = append(args, "https://a:b@c.example")
		}
		if all := run(t, args); strings.Contains(all, typedPassword) || !strings.Contains(all, "not shown") {
			t.Errorf("%q: want a refusal without the login:\n%s", args, all)
		}
	}
	// a message quotes a word, which writes some of its characters anew
	quoted := `at https://some"one:` + typedPassword + `@host.example`
	for _, args := range [][]string{
		{"query", "SELECT 1", "--offset=" + quoted},
		{"query", "SELECT 1", "--offset", quoted},
		{"query", "SELECT 1", "--hook=" + quoted},
		{quoted},
		{"journal", "list", quoted},
		{"query", "SELECT 1", "--offset=at https://some\\one:" + typedPassword + "@host.example"},
		{"at https://some\\one:" + typedPassword + "@host.example"},
	} {
		if all := run(t, args); strings.Contains(all, typedPassword) || !strings.Contains(all, "not shown") {
			t.Errorf("%q: want a refusal without the login:\n%s", args, all)
		}
	}
	for _, args := range [][]string{{"query", "SELECT 1", "--offset", "abc"}, {"query", "SELECT 1", "--offset=at https://host.example:8080/@scope/pkg"}} {
		if all := run(t, args); !strings.Contains(all, `invalid argument`) || !strings.Contains(all, strings.TrimPrefix(args[len(args)-1], "--offset=")) {
			t.Errorf("%q: want the word as typed:\n%s", args, all)
		}
	}
}
