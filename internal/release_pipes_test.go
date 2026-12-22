package internal

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// earlyReader is a pipe into a program that may leave before it has read all of its input: head, a
// grep that stops at a match (-q, -m and their long names) and a sed that quits.
var earlyReader = regexp.MustCompile(`(?m)(?:^|[^|])\|&?\s*(?:head\b` +
	// grep, then its own words alone, so a test's -eq past the pipe's end is not read as grep's
	`|grep(?:[ \t]+(?:'[^']*'|"[^"]*"|[^ \t\n|;&()<>'"]+))*?[ \t]+(?:-[a-zA-Z]*[qm][0-9]*\b|--quiet\b|--silent\b|--max-count\b)` +
	// sed with a q that ends a command of its script
	`|sed\b[^|\n]*?[0-9$/{;'" \t]q[ \t]*(?:$|[;}'"]))`)

// earlyReaderProblems: in a script that sets pipefail, such a pipe ends 141 whenever the writer is
// still writing, a race that reds a run with nothing wrong.
func earlyReaderProblems(name, script string) []string {
	if !strings.Contains(script, "pipefail") {
		return nil
	}
	var code strings.Builder
	for line := range strings.Lines(strings.ReplaceAll(script, "\\\n", " ")) {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code.WriteString(line)
		}
	}
	var out []string
	for _, m := range earlyReader.FindAllString(code.String(), -1) {
		out = append(out, name+" sets pipefail and pipes into a reader that ends early: "+strings.TrimSpace(m))
	}
	return out
}

// TestNoScriptUnderPipefailEndsItsPipeEarly holds every script under .github/scripts to
// earlyReaderProblems, with a plant for each reader and the forms it spares.
func TestNoScriptUnderPipefailEndsItsPipeEarly(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(filepath.Join(root, ".github", "scripts"))
	if err != nil {
		t.Fatal(err)
	}
	held := 0
	for _, e := range entries {
		name := ".github/scripts/" + e.Name()
		script := read(t, name)
		if strings.Contains(script, "pipefail") {
			held++
		}
		for _, p := range earlyReaderProblems(name, script) {
			t.Error(p)
		}
	}
	if held == 0 {
		t.Fatal("no script under .github/scripts sets pipefail, so nothing was held")
	}
	const head = "set -euo pipefail\n"
	for _, plant := range []string{
		"ldd --version | head -1", "ldd --version |head", "go env |\n  head -n 1", "go env \\\n  | head -1", "go env |& head -1",
		"go env | grep -q cgo", "go env | grep -Eq cgo", "go env | grep -E cgo --quiet", "go env | grep --silent cgo",
		"go env | grep -m1 cgo", "go env | grep --max-count=1 cgo",
		"go env | sed 1q", "go env | sed -n '1{p;q}'", "go env | sed '/cgo/q'",
	} {
		if len(earlyReaderProblems("plant", head+plant+"\n")) != 1 {
			t.Errorf("the plant %q was not refused once", plant)
		}
	}
	for _, spared := range []string{
		"ldd --version | sed -n 1p", "go env | grep -c .", "go env | grep -oE 'sha256:q'", "test -f x || head -1 x",
		"head -1 go.mod", "# ldd --version | head -1", "go env | sed -E 's/quiet/q /'", "go env | tail -n 1",
	} {
		if p := earlyReaderProblems("spared", head+spared+"\n"); len(p) != 0 {
			t.Errorf("%q was refused: %v", spared, p)
		}
	}
	if p := earlyReaderProblems("plain", "set -eu\nldd --version | head -1\n"); len(p) != 0 {
		t.Errorf("a script without pipefail was refused: %v", p)
	}
}
