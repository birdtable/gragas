package coreapi

import (
	"context"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

type refusingRunner struct{ port.StepRunner }

func (refusingRunner) Run(context.Context, int, int, plugin.Step) (plugin.Result, error) {
	return plugin.Result{}, port.ErrRefused
}

type oneFile struct{ port.Tree }

func (oneFile) List(model.Root, string, model.Scope) ([]model.Entry, error) {
	return []model.Entry{{Path: "a.txt", Size: 1}}, nil
}

func (oneFile) ReadWithin(model.Root, string, int64, port.Names) ([]byte, error) {
	return []byte("a"), nil
}

type countingWriter struct {
	port.Writer
	wrote int
}

func (w *countingWriter) Replace(model.Root, string, []byte) error {
	w.wrote++
	return nil
}

// TestTheMirrorIsHeldToTheBoundFolder: nothing is mirrored when the runner
// refuses the scratch folder.
func TestTheMirrorIsHeldToTheBoundFolder(t *testing.T) {
	t.Parallel()
	w := &countingWriter{}
	c := closing{StepRunner: refusingRunner{}, tree: oneFile{}, writer: w, root: "/p", scratch: "/s"}
	_, err := c.Run(t.Context(), 1, 1, plugin.Step{Read: &plugin.Read{Glob: "*.txt"}})
	if !errors.Is(err, port.ErrRefused) || w.wrote != 0 {
		t.Errorf("Run = %v with %d files mirrored, want a refusal and none", err, w.wrote)
	}
}
