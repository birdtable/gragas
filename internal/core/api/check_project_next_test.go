package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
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
		{"a member the pin's format refuses", map[string]string{git: "gitdir: x\n", pin: onePin(`"name":"example","source":"book","tag":"1.0.0"`, `"part:go"`)},
			"edit .gragas/pin.json:1, then run gragas fetch"},
		{"a member of the entry at the top", map[string]string{git: "gitdir: x\n", pin: `{"format":1,"rulebook":"example","source":"book","tags":["part:go"]}` + "\n"},
			"set the project up anew, in this order. " + project.PinAnew},
		{"no rulebooks, and a member twice", map[string]string{git: "gitdir: x\n", pin: `{"format":1,"rulebook":"example","rulebook":"example","source":"book","tags":["part:go"]}` + "\n"},
			"edit .gragas/pin.json:1, then run gragas fetch"},
		{"no rulebooks, and longer than a pin is", map[string]string{git: "gitdir: x\n", pin: `{"format":1,"rulebook":"` + strings.Repeat("r", 64<<10) + `","tags":["part:go"]}` + "\n"},
			"edit .gragas/pin.json, then run gragas fetch"},
		{"no JSON", map[string]string{git: "gitdir: x\n", pin: "rulebook: example\n"},
			"edit .gragas/pin.json:1, then run gragas fetch"},
		{"no rulebooks, of a newer format", map[string]string{git: "gitdir: x\n", pin: `{"format":99,"rulebook":"example","source":"book","tags":["part:go"]}` + "\n"},
			"install a gragas that reads pin format 99"},
		{"a pin that is a folder", map[string]string{git: "gitdir: x\n", pin + "/inside": "a\n"},
			"edit .gragas/pin.json, then run gragas fetch"},
		{"a pin newer than this gragas reads", map[string]string{git: "gitdir: x\n", pin: `{"format":99,"rulebooks":[{"name":"example","source":"book"}],"tags":["part:go"]}` + "\n"},
			"install a gragas that reads pin format 99"},
		{"a source that is not there", map[string]string{git: "gitdir: x\n", pin: onePin(`"name":"example","source":"book"`, `"part:go"`)},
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
