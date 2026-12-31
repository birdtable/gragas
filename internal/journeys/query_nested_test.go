package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestAQueryLeavesAFileOfANestedProjectToIt: a file of a folder with its own
// pin is answered as explain answers it, in the same words and with the same
// exit code, and in a hook it informs. Among files of this project the others
// are answered and it is named.
// Risk: the outer project's rules are handed over as the nested file's.
func TestAQueryLeavesAFileOfANestedProjectToIt(t *testing.T) {
	t.Parallel()
	dir, env := queryRulesProject(t), ruleEnv(t)
	env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = "200", ""
	pin, err := os.ReadFile(filepath.Join(dir, ".gragas", "pin.json"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"x/.gragas/pin.json": string(pin), "x/b/y.go": "package b\n", "z/.gragas/pin.json": string(pin), "z/c.go": "package z\n"} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const named = "x/b/y.go is in x, a project of its own: run the next line from x"
	said := func(r result) string { return strings.Join(strings.Fields(r.stdout+r.stderr), " ") }
	const sql = "SELECT unnest($files) AS path"
	for _, c := range []struct {
		name, stdin string
		code        int
		args        []string
		next        string
	}{
		{"its rules", "", 4, []string{"--file", "x/b/y.go"}, "gragas query --file ./b/y.go"},
		{"a select", "", 4, []string{sql, "--file", "x/b/y.go"}, "--file ./b/y.go"},
		{"from standard input", "x/b/y.go\n", 4, []string{"--files-from", "-"}, "gragas query --file ./b/y.go"},
		{"in a hook", "", 0, []string{"--file", "x/b/y.go", "--hook"}, "gragas query --file ./b/y.go"},
	} {
		r := queryRun(t, dir, env, c.stdin, c.args...)
		if got := said(r); r.code != c.code || !strings.Contains(got, named) || !strings.Contains(got, c.next) || strings.Contains(got, "go.errors.1") {
			t.Errorf("%s: exit %d, want %d, %q, the line %q and no rule\n%s", c.name, r.code, c.code, named, c.next, got)
		}
	}
	for _, args := range [][]string{
		{"--file", "a/main.go", "--file", "x/b/y.go"},
		{"--file", "a/main.go", "--file", "x/b/y.go", "--json"},
		{sql, "--file", "a/main.go", "--file", "x/b/y.go"},
		{sql, "--file", "a/main.go", "--file", "x/b/y.go", "--json"},
	} {
		r := queryRun(t, dir, env, "", args...)
		got := said(r)
		want := "go.errors.1"
		if args[0] == sql {
			want = "a/main.go"
		}
		// the path may stand in the note alone, never in an answered row
		if r.code != 0 || !strings.Contains(got, want) || !strings.Contains(got, named) || strings.Count(got, "x/b/y.go") != 1 {
			t.Errorf("%q: exit %d, want 0, %q answered and %q named once\n%s", args, r.code, want, named, got)
		}
	}
	// every file nested, in two projects: the line answers the first, and the
	// words name the other
	r := queryRun(t, dir, env, "", "--file", "x/b/y.go", "--file", "z/c.go")
	if got := said(r); r.code != 4 || !strings.Contains(got, named+"; z is a project of its own too") || !strings.Contains(got, "gragas query --file ./b/y.go") {
		t.Errorf("two nested projects: exit %d\n%s", r.code, got)
	}
	// a line that would hold a listed name is not repeated
	list := filepath.Join(testenv.TempDir(t), "names")
	if err := os.WriteFile(list, []byte("zorbquux\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env["GRAGAS_NAMES_FILE"] = list
	for _, args := range [][]string{{"SELECT 'zorbquux'"}, {"SELECT 'zorbquux'", "--json"}, {sql, "--param", "who=zorbquux"}} {
		r := queryRun(t, dir, env, "", append(args, "--file", "x/b/y.go")...)
		if got := said(r); r.code != 4 || !strings.Contains(got, "gragas query --help") || strings.Contains(got, "zorbquux") {
			t.Errorf("%q: exit %d, want 4, the command's help and no listed name\n%s", args, r.code, got)
		}
	}
	// nor is a line that would hold an address's login, with or with no list
	for _, held := range []string{"", list} {
		env["GRAGAS_NAMES_FILE"] = held
		for _, more := range [][]string{nil, {"--json"}} {
			args := append([]string{sql, "--param", "x=https://someone:made-up@host/", "--file", "x/b/y.go"}, more...)
			r := queryRun(t, dir, env, "", args...)
			if got := said(r); r.code != 4 || !strings.Contains(got, "gragas query --help") || strings.Contains(got, "made-up") || strings.Contains(got, "someone") {
				t.Errorf("%q: exit %d, want 4, the command's help and no login\n%s", args, r.code, got)
			}
		}
	}
}
