package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/dev/say"
)

// plantedRepeat is the real tools.yaml with the row of id written a second time
// straight after the first, one sum of the copy changed, in a folder of its own,
// and the 1-based lines of the two "  - id: <id>" lines.
func plantedRepeat(t *testing.T, id string) (dir string, first, second int) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "tools.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	start, end := -1, len(lines)
	for n, line := range lines {
		switch {
		case line == "  - id: "+id:
			start = n
		case start >= 0 && n > start && strings.HasPrefix(line, "  - id: "):
			end = n
		}
		if end != len(lines) {
			break
		}
	}
	if start < 0 {
		t.Fatalf("tools.yaml has no row for %s", id)
	}
	row := append([]string{}, lines[start:end]...)
	changed := false
	for n, line := range row {
		if i := strings.Index(line, "sha256: "); i >= 0 && !changed {
			sum := line[i+len("sha256: "):]
			flip := byte('0')
			if sum[0] == '0' {
				flip = '1'
			}
			row[n] = line[:i+len("sha256: ")] + string(flip) + sum[1:]
			changed = true
		}
	}
	if !changed {
		t.Fatalf("the row of %s pins no sha256 to change", id)
	}
	planted := append(append(append([]string{}, lines[:end]...), row...), lines[end:]...)
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tools.yaml"), []byte(strings.Join(planted, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, start + 1, end + 1
}

// TestAToolIdWrittenTwiceIsRefusedOnceWhereTheFileIsRead (gragas#1488): a
// tools.yaml that names an id twice is red, naming the id and both lines, for a
// release tool and for a go tool, and every reader of the file shares the one
// refusal: fetch and tools-check each read the file through it. The real file
// stays green.
func TestAToolIdWrittenTwiceIsRefusedOnceWhereTheFileIsRead(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"golangci-lint", "go-licenses"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			dir, first, second := plantedRepeat(t, id)
			want := fmt.Sprintf("tools.yaml writes the tool id %s twice, at line %d and line %d", id, first, second)
			if _, err := readPinsFile(filepath.Join(dir, "tools.yaml")); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("readPinsFile: %v, want it to say %q", err, want)
			}
			err := fetchTool(t.Context(), fetchJob{dir: dir, id: id, platform: "linux/amd64", check: true}, &say.Speaker{W: &bytes.Buffer{}})
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("fetch of %s: %v, want it to say %q", id, err, want)
			}
			got := toolsCheck(t.Context(), toolsCheckJob{environ: os.Environ(), dir: dir, platform: "linux/amd64", goTools: []string{id}}, &say.Speaker{W: &bytes.Buffer{}})
			if !strings.Contains(strings.Join(got, "\n"), want) {
				t.Errorf("tools-check of %s: %q, want a line with %q", id, got, want)
			}
			built := false
			goJob := toolsGoJob{
				check: toolsCheckJob{environ: os.Environ(), dir: dir, platform: "linux/amd64"},
				tools: []goTool{{id: id, pkg: "example.com/" + id}},
				build: func(context.Context, goToolBuild) error { built = true; return nil },
			}
			problems := toolsGo(t.Context(), goJob, &say.Speaker{W: &bytes.Buffer{}})
			if !strings.Contains(strings.Join(problems, "\n"), want) || built {
				t.Errorf("tools-go of %s: %q, built %v, want a line with %q and no build", id, problems, built, want)
			}
		})
	}
}

// TestTheRealToolsFileWritesNoToolIdTwice (gragas#1488): the repository's own
// tools.yaml reads through the refusal, and the two lines it names are the
// two rows' own.
func TestTheRealToolsFileWritesNoToolIdTwice(t *testing.T) {
	t.Parallel()
	if _, err := readPinsFile(filepath.Join("..", "..", "tools.yaml")); err != nil {
		t.Error(err)
	}
	id, first, second := repeatedToolID([]byte("tools:\n  - id: a\n    from: go\n  - id: b\n  - id: a\n"))
	if id != "a" || first != 2 || second != 5 {
		t.Errorf("repeatedToolID = %q, %d, %d, want a, 2, 5", id, first, second)
	}
}
