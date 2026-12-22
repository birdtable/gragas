package tool_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestEveryStepIsHeldToTheBoundFolder: a step after the scratch folder's name
// came to stand for another folder, by a link or by a folder of its own, is
// refused, reads nothing from it and places nothing in it.
func TestEveryStepIsHeldToTheBoundFolder(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a link", "another folder"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, tl, _ := steps(t, model.Isolated, plugin.LevelIsolated, &notes{})
			dir := filepath.FromSlash(s.Scratch.Dir)
			r := bind(t, tl, s)
			other := filepath.FromSlash(private(t))
			if err := os.WriteFile(filepath.Join(other, "there.txt"), []byte("was"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(dir, filepath.Join(filepath.FromSlash(private(t)), "moved")); err != nil {
				t.Fatal(err)
			}
			now := other
			if name == "a link" {
				testenv.Link(t, other, dir)
			} else {
				now = dir
				if err := os.Rename(other, dir); err != nil {
					t.Fatal(err)
				}
			}
			res, err := r.Run(t.Context(), 2, 1, plugin.Step{Read: &plugin.Read{Glob: "*.txt"}})
			if !errors.Is(err, port.ErrRefused) || len(res.Files) != 0 {
				t.Errorf("the read = %d files, %v, want none and a refusal", len(res.Files), err)
			}
			placed := "new"
			step := runOf()
			step.Run.Place = []plugin.File{{Path: "new.txt", Data: plugin.Bytes{Text: &placed}}}
			if _, err := r.Run(t.Context(), 2, 2, step); !errors.Is(err, port.ErrRefused) {
				t.Errorf("the step that places a file = %v, want a refusal", err)
			}
			if _, err := os.Lstat(filepath.Join(now, "new.txt")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("new.txt = %v, want none", err)
			}
		})
	}
}
