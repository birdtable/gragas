package journeys

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestAProjectsWordsAreShownAsItsOwn: a project gives go.errors.3 its own
// sentence, reasoning and examples; check --list and explain say they are the
// project's, and explain shows the rulebook's beside them. Each output against
// its golden. Risk: a project's words read as the rulebook's.
func TestAProjectsWordsAreShownAsItsOwn(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	env["GRAGAS_NAMES_FILE"] = ""
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	first := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init", run(t, dir, env, "init", "--kind", "project", "--rulebook", first.name, "--from", source.bare,
		"--version", first.version, "--tags", "part:go", "--publisher", "alex", "--apply"), 0, "done")
	put(t, dir, map[string]string{"examples/good.go": "package examples\n", "examples/bad.go": "package examples // bad\n"})
	pin := filepath.Join(".gragas", "pin.json")
	write(t, dir, pin, strings.TrimSuffix(strings.TrimRight(read(t, dir, pin), "\n"), "}")+
		`,"change":[{"rule":"go.errors.3","sentence":"Keep the cause of an error.","reason_text":"Our logs are read by the cause.",`+
		`"examples":{"good":"examples/good.go","bad":"examples/bad.go"},"reason":"Our logs."}]}`+"\n")
	commitAll(t, dir, env)

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"words-explain", []string{"explain", "go.errors.3"}},
		{"words-check-list", []string{"check", "--list"}},
	} {
		r := run(t, dir, env, tc.args...)
		if said := r.stdout + r.stderr; !strings.Contains(said, "Keep the cause of an error.") {
			t.Errorf("%s does not say the project's sentence:\n%s", tc.name, said)
		}
		uitest.Golden(t, tc.name+"-80", transcript(tc.args, r))
	}

	// a file git does not track may hold a secret: no command says its text
	put(t, dir, map[string]string{".gitignore": "secret.go\n", "examples/secret.go": "package hunter2\n"})
	write(t, dir, pin, strings.Replace(read(t, dir, pin), "examples/bad.go", "examples/secret.go", 1))
	commitAll(t, dir, env)
	for _, args := range [][]string{{"explain", "go.errors.3"}, {"check"}} {
		r := run(t, dir, env, args...)
		said := r.stdout + r.stderr
		if strings.Contains(said, "hunter2") {
			t.Errorf("%v says the text of a file git does not track:\n%s", args, said)
		}
		if args[0] == "check" && !strings.Contains(strings.Join(strings.Fields(said), " "), "is not tracked: add it to git") {
			t.Errorf("check does not say the example is not tracked:\n%s", said)
		}
	}
}
