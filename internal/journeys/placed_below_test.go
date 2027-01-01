package journeys

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// sameFromBelow holds check and explain, called in the project svc of dir and
// in its folder src, to the same end and the same answer: as the project was
// set up, and with an ast-grep rule switched off on the CI line.
// Risk: the real ast-grep is not read from below a project's folder, so check
// passes there over what it finds in the folder.
func sameFromBelow(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	// both called gives exit code and the parts of the document that say what was found and what was not read
	answered := func(at string, parts []string, args ...string) (int, string) {
		t.Helper()
		r := run(t, filepath.Join(dir, at), env, append(args, "--json")...)
		var doc map[string]json.RawMessage
		if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
			t.Fatalf("%q in %s gave no JSON document: %v\n%s%s", args, at, err, r.stdout, r.stderr)
		}
		var said strings.Builder
		for _, part := range parts {
			said.WriteString(part + ": " + string(doc[part]) + "\n")
		}
		return r.code, said.String()
	}
	both := func(when string, end int, says string) {
		t.Helper()
		for _, c := range []struct {
			args, parts []string
		}{
			{[]string{"check"}, []string{"findings", "not_checked"}},
			{[]string{"explain", "go.errors.3"}, []string{"observations", "not_read"}},
		} {
			code, here := answered("svc", c.parts, c.args...)
			below, there := answered("svc/src", c.parts, c.args...)
			t.Logf("%s, %q: svc ended %d\n%ssvc/src ended %d\n%s", when, c.args, code, here, below, there)
			if below != code || there != here {
				t.Errorf("%s, %q: svc/src answers otherwise than svc", when, c.args)
			}
			if c.args[0] == "check" && (code != end || !strings.Contains(here, says)) {
				t.Errorf("%s: check in svc ended %d, want %d saying %q", when, code, end, says)
			}
		}
	}
	both("as set up", 0, "")

	const workflow = ".github/workflows/ci.yml"
	was := read(t, dir, workflow)
	off := strings.Replace(was, "ast-grep scan", "ast-grep scan --off=no-console", 1)
	if off == was {
		t.Fatalf("no ast-grep step to switch a rule off in\n%s", was)
	}
	put(t, dir, map[string]string{workflow: off})
	both("no-console off on the CI line", 1, "no-console")
	put(t, dir, map[string]string{workflow: was})
}
