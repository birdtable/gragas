package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-proc/proc"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// The root's config leaves two packages out. Somebody who follows every line
// init prints has a CI that runs both packages' configs. Risk: init prints the
// root's line alone, and no CI step ever checks a package.
func TestFollowingInitsLinesRunsEachPackagesConfig(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	source := newBuiltSource(t, env)
	wiring := `"delivery": "extend", "extends": true, "config": {"files": ["standin.json"]}, "wiring": {"run_line": "sh lint.sh", "run_line_config": "sh lint.sh {config}"}`
	servePresetsWired(t, source.book, func(args ...string) result { return run(t, source.book, env, args...) }, "golangci-lint", wiring)
	commitAll(t, source.book, env)
	built := source.release(t, "")
	dir := newFolder(t)
	for _, folder := range []string{"a/.gragas", "b/.gragas"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(folder)), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, dir, filepath.FromSlash(folder+"/manifest.json"), `{"format":1,"parts":["base"]}`+"\n")
	}
	// the stand-in for the tool's program: it says which config it was run on
	write(t, dir, "lint.sh", "echo \"${1:-standin.json}\" >>ran.log\n")
	write(t, dir, "go.mod", "module example.com/two\n\ngo 1.26\n")
	write(t, dir, "standin.json", `{"exclude": ["a", "b"]}`+"\n")
	write(t, dir, filepath.FromSlash("a/standin.json"), "{}\n")
	write(t, dir, filepath.FromSlash("b/standin.json"), "{}\n")
	commitAll(t, dir, env)
	args := append(source.initArgs(built), "--tools", "golangci-lint", "--apply", "--json")
	r := run(t, dir, env, args...)
	if r.code != 0 {
		t.Fatalf("init: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	var doc struct {
		Data struct {
			Lines []struct{ Kind, Tool, Text string } `json:"lines"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("init's document does not read: %v\n%s", err, r.stdout)
	}
	for _, line := range doc.Data.Lines {
		switch {
		case line.Kind == "import":
			t.Fatalf("init prints a line this journey does not follow: %+v", line)
		case line.Kind == "ci" && line.Tool == "golangci-lint":
			// the line goes in on stdin, as a CI step hands it to its shell
			out, code, err := toItsEnd(t, proc.Cmd{Path: shPath(t), Args: []string{"-s"}, Dir: dir, Drain: 10 * time.Second,
				Env: configtest.Inherited(), Stdin: strings.NewReader(line.Text + "\n")})
			if err != nil || code != 0 {
				t.Fatalf("%s: exit %d, %v\n%s", line.Text, code, err, out)
			}
		}
	}
	if got, want := read(t, dir, "ran.log"), "standin.json\na/standin.json\nb/standin.json\n"; got != want {
		t.Errorf("the configs run are %q, want %q\n%s", got, want, r.stdout)
	}
}
