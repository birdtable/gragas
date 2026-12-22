package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestProjectNextNamesTheEditOfAPinThatDidNotLoad: the not ready a pin that
// did not load comes back as from CheckProjectAt carries its own line to type,
// the edit at the pin's file and line or the gragas to install, and a project
// not ready for another reason carries none, so the caller keeps its own.
func TestProjectNextNamesTheEditOfAPinThatDidNotLoad(t *testing.T) {
	t.Parallel()
	const pin = ".gragas/pin.json"
	git := ".git"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"a member the pin's format refuses", map[string]string{git: "gitdir: x\n", pin: `{"format":1,"rulebook":"example","source":"book","tag":"1.0.0","tags":["part:go"]}` + "\n"},
			"edit .gragas/pin.json:1, then run gragas fetch"},
		{"a pin not in the form gragas writes", map[string]string{git: "gitdir: x\n", pin: `{"rulebook":"example","format":1,"source":"book","tags":["part:go"]}` + "\n"},
			"edit .gragas/pin.json:1, then run gragas fetch"},
		{"a pin that is a folder", map[string]string{git: "gitdir: x\n", pin + "/inside": "a\n"},
			"edit .gragas/pin.json, then run gragas fetch"},
		{"a YAML pin of a release, whose init line is filled", map[string]string{git: "gitdir: x\n", ".gragas/pin.yaml": "rulebook: example\nsource: https://example.com/book.git\nversion: 1.0.0\ncontent_hash: t2:" + strings.Repeat("a", 64) + "\nparts: [go]\nformat: 3\n"},
			"gragas init --kind project --rulebook example --from https://example.com/book.git --version 1.0.0 --content-hash t2:" + strings.Repeat("a", 64) + " --parts go"},
		{"a YAML pin of a folder, which makes no line", map[string]string{git: "gitdir: x\n", ".gragas/pin.yaml": "rulebook: example\nsource: book\nparts: [go]\nformat: 1\n"},
			"edit .gragas/pin.yaml, then run gragas fetch"},
		{"a pin newer than this gragas reads", map[string]string{git: "gitdir: x\n", pin: `{"format":99,"rulebook":"example","source":"book","tags":["part:go"]}` + "\n"},
			"install a gragas that reads pin format 99"},
		{"a source that is not there", map[string]string{git: "gitdir: x\n", pin: `{"format":1,"rulebook":"example","source":"book","tags":["part:go"]}` + "\n"},
			""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed("/w/repo", c.files)
			_, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pin, asked())
			if err == nil {
				t.Fatal("CheckProjectAt of the project = nil; want it not ready")
			}
			if got := coreapi.ProjectNext(err, "gragas fetch", spaced); got != c.want {
				t.Errorf("ProjectNext(%v) = %q, want %q", err, got, c.want)
			}
		})
	}
}

// spaced is a line maker that puts a space between the words.
func spaced(argv []string) (string, error) { return strings.Join(argv, " "), nil }
