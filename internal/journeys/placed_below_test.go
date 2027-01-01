package journeys

import (
	"encoding/json"
	"path/filepath"
	"slices"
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
		astGrepRead(t, at, args[0], doc)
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
	// a scan with a flag of the project's own is not the step that holds the rule
	both("no-console off on the CI line", 1, "go.errors.3: no CI step runs")
	put(t, dir, map[string]string{workflow: was})
}

// astGrepRead fails where the document of command, called in at, says ast-grep
// was not read: two calls that read nothing would answer alike.
func astGrepRead(t *testing.T, at, command string, doc map[string]json.RawMessage) {
	t.Helper()
	rows := func(part string) (tools []string) {
		var held []struct {
			Tool string `json:"tool"`
			Word string `json:"word"`
			Msg  string `json:"msg"`
		}
		if data := doc[part]; data != nil {
			if err := json.Unmarshal(data, &held); err != nil {
				t.Fatalf("%s in %s: %s is no list of rows: %v\n%s", command, at, part, err, data)
			}
		}
		for _, row := range held {
			// an observation with no word established nothing
			if part == "observations" && row.Word == "" {
				continue
			}
			if part != "not_checked" || strings.HasPrefix(row.Msg, "ast-grep rules were not checked") {
				tools = append(tools, row.Tool)
			}
		}
		return tools
	}
	if command == "check" {
		if slices.Contains(rows("not_checked"), "ast-grep") {
			t.Errorf("check in %s did not read ast-grep: %s", at, doc["not_checked"])
		}
		return
	}
	if !slices.Contains(rows("observations"), "ast-grep") || slices.Contains(rows("not_read"), "ast-grep") {
		t.Errorf("explain in %s did not read ast-grep: observations %s, not read %s", at, doc["observations"], doc["not_read"])
	}
}
