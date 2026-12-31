package main

import (
	"bytes"
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/dev/gate"
)

// openTree writes the four files open reads, each list empty but where plant
// writes otherwise, and runs the command over them.
func openTree(t *testing.T, plant map[string]string, args ...string) (int, string) {
	t.Helper()
	dir := testenv.TempDir(t)
	files := map[string]string{
		"docs/command-tree.json": `{"not_built": []}`,
		"gate/baselines.yaml":    "console_allow: []\n",
		"gate/exemptions.json":   `{"exemptions": []}`,
		"docs/surface.md":        "- `Clock` (type) **internal**: the module's own.\n",
	}
	maps.Copy(files, plant)
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := machine{
		today: func() string { return "2030-01-01" },
		book: func(string) (rulesOf, error) {
			return func() ([]gate.Rule, error) { return []gate.Rule{{ID: "a.b.1", Status: "active"}}, nil }, nil
		},
	}
	var out, errs bytes.Buffer
	code := runWith(context.Background(), m, append([]string{"open", "-C", dir}, args...), &out, &errs)
	return code, out.String() + errs.String()
}

func TestOpenPassesOverEmptyLists(t *testing.T) {
	code, out := openTree(t, nil)
	want := "open: not-built 0\nopen: baselines 0\nopen: exemptions 0\nopen: waivers 0\nopen: experimental 0\n"
	if code != exitDone || out != want {
		t.Fatalf("code %d, out %q", code, out)
	}
}

func TestOpenRefusesEachListThatWasNotAccepted(t *testing.T) {
	row := func(expires string) string {
		return `{"exemptions": [{"id": "x", "rule": "a.b.1", "path": ".", "reason": "r", "exit": "docs/surface.md", "owner": "o", "expires": "` + expires + `"}]}`
	}
	for _, c := range []struct {
		file, text, over string
	}{
		{"docs/command-tree.json", `{"not_built": ["sync"]}`, "not-built 1, accepted 0"},
		{"gate/baselines.yaml", "console_allow:\n  - {message: m}\n", "baselines 1, accepted 0"},
		{"gate/exemptions.json", row("2029-01-01"), "exemptions 1, accepted 0"},
		{"gate/exemptions.json", row("2031-01-01"), "waivers 1, accepted 0"},
		{"docs/surface.md", "- `Clock` (type) **experimental**\n", "experimental 1, accepted 0"},
	} {
		if code, out := openTree(t, map[string]string{c.file: c.text}); code != exitFailed || !strings.Contains(out, c.over) {
			t.Errorf("%s: code %d, out %q", c.over, code, out)
		}
	}
}

func TestOpenAcceptsUpToTheCount(t *testing.T) {
	plant := map[string]string{"docs/surface.md": "(a) **experimental**\n(b) **experimental**\n"}
	if code, out := openTree(t, plant, "--accept", "experimental=2"); code != exitDone {
		t.Fatalf("code %d, out %q", code, out)
	}
	if code, out := openTree(t, plant, "--accept", "experimental=1"); code != exitFailed {
		t.Fatalf("code %d, out %q", code, out)
	}
}

func TestOpenRefusesAFileWithNoList(t *testing.T) {
	for file, text := range map[string]string{"docs/command-tree.json": "{}", "gate/baselines.yaml": "api_types: 1\n"} {
		if code, out := openTree(t, map[string]string{file: text}); code != exitFailed || !strings.Contains(out, "holds no such list") {
			t.Errorf("%s: code %d, out %q", file, code, out)
		}
	}
	if code, _ := openTree(t, nil, "--accept", "nothing=1"); code != exitUsage {
		t.Errorf("an unknown list: code %d", code)
	}
}
