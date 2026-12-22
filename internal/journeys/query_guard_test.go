package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAnAnswerOverTheSizeGuardSaysWhatIsLeftOutAndTheNextCommand: the built
// binary cuts an answer at the guard of the project file or of the flag, says
// how many rows are left out and the command that gives them, and prints what
// the file holds that no setting reads. A value the file cannot hold is
// refused, and a flag that holds none is usage. A cut answer leaves every file of
// the rulebook as it was.
// Risk: a part of an answer read as the whole of it.
func TestAnAnswerOverTheSizeGuardSaysWhatIsLeftOutAndTheNextCommand(t *testing.T) {
	t.Parallel()
	dir, env := queryBook(t), ruleEnv(t)
	const ordered = "SELECT rule_id FROM rules ORDER BY rule_id"
	settings := func(text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, ".gragas"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".gragas", "settings.json"), []byte(text+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	settings(`{"size_guard_tokens":1,"size_gard":5}`)

	before := readTree(t, dir)
	r := queryRun(t, dir, env, "", ordered)
	said := r.stdout + r.stderr
	for _, want := range []string{"go.errors.1", "rows 1 to 1 of 2 rows", "1 left out", "1-token guard", "--offset 1", "size_gard"} {
		if r.code != 0 || !strings.Contains(said, want) {
			t.Errorf("cut: exit %d, want 0 and %q\n%s", r.code, want, said)
		}
	}
	if strings.Contains(said, "go.errors.2") {
		t.Errorf("cut: the row past the guard is printed\n%s", said)
	}

	type cutDoc struct {
		Rows     [][]any
		Findings []struct {
			File    string
			Message string
		}
		Cut *struct {
			From    int
			Total   int `json:"total_rows"`
			LeftOut int `json:"left_out"`
			Next    string
		}
	}
	read := func(args ...string) cutDoc {
		t.Helper()
		r := queryRun(t, dir, env, "", append(args, "--json")...)
		var doc cutDoc
		if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil || r.code != 0 {
			t.Fatalf("query %q: exit %d, %v\n%s%s", args, r.code, err, r.stdout, r.stderr)
		}
		return doc
	}
	first := read(ordered)
	if first.Cut == nil || first.Cut.Total != 2 || first.Cut.LeftOut != 1 || !strings.Contains(first.Cut.Next, "--offset 1") || !strings.Contains(first.Cut.Next, "--json") {
		t.Errorf("first page: cut %+v", first.Cut)
	}
	if len(first.Findings) != 1 || !strings.Contains(first.Findings[0].Message, "size_gard") {
		t.Errorf("findings = %+v, want the unknown name", first.Findings)
	}
	last := read(ordered, "--offset", "1")
	if len(last.Rows) != 1 || last.Rows[0][0] != "go.errors.2" || last.Cut == nil || last.Cut.LeftOut != 0 || last.Cut.Next != "" {
		t.Errorf("last page: %+v, cut %+v", last.Rows, last.Cut)
	}
	if whole := read(ordered, "--size-guard", "1000"); len(whole.Rows) != 2 || whole.Cut != nil {
		t.Errorf("under the flag's guard: %+v, cut %+v", whole.Rows, whole.Cut)
	}

	if changed := changedFiles(before, readTree(t, dir)); len(changed) != 0 {
		t.Errorf("the rulebook changed under the cut answers: %v", changed)
	}
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{ordered, "--size-guard", "0"}, 2, "--size-guard"},
		{[]string{ordered, "--offset", "-1"}, 2, "--offset"},
		{[]string{ordered, "--offset", "3"}, 2, "past the answer"},
	} {
		if r := queryRun(t, dir, env, "", c.args...); r.code != c.code || !strings.Contains(r.stdout+r.stderr, c.want) {
			t.Errorf("%q: exit %d, want %d and %q\n%s%s", c.args, r.code, c.code, c.want, r.stdout, r.stderr)
		}
	}
	settings(`{"size_guard_tokens":0}`)
	if r := queryRun(t, dir, env, "", ordered); r.code != 5 || !strings.Contains(r.stdout+r.stderr, "size_guard_tokens") {
		t.Errorf("a guard of 0 in the file: exit %d, want 5\n%s%s", r.code, r.stdout, r.stderr)
	}
}
