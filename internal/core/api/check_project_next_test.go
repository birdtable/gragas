package coreapi_test

import (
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
	const pin = ".gragas/pin.yaml"
	git := ".git"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"a key the pin's format refuses", map[string]string{git: "gitdir: x\n", pin: "format: 1\nversion: 1.0.0\nrulebook: example\nsource: book\nparts: [go]\n"},
			"edit .gragas/pin.yaml:2, then run gragas fetch"},
		{"the spec's kinds", map[string]string{git: "gitdir: x\n", pin: "rulebook: example\nsource: book\nparts: [go]\nformat: 1\nkinds: [service]\n"},
			"edit .gragas/pin.yaml:5, then run gragas fetch"},
		{"a pin that is a folder", map[string]string{git: "gitdir: x\n", pin + "/inside": "a\n"},
			"edit .gragas/pin.yaml, then run gragas fetch"},
		{"a pin newer than this gragas reads", map[string]string{git: "gitdir: x\n", pin: "rulebook: example\nsource: book\nparts: [go]\nformat: 99\n"},
			"install a gragas that reads pin format 99"},
		{"a source that is not there", map[string]string{git: "gitdir: x\n", pin: "rulebook: example\nsource: book\nparts: [go]\nformat: 1\n"},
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
			if got := coreapi.ProjectNext(err, "gragas fetch"); got != c.want {
				t.Errorf("ProjectNext(%v) = %q, want %q", err, got, c.want)
			}
		})
	}
}
