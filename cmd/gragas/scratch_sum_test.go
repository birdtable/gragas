package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/host/sandbox"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// TestTheStagedFolderIsSummedByTheSandboxRoot: the two adapters together, as
// a release stages its folder: git's Sum of the sandbox's Root, then Release.
func TestTheStagedFolderIsSummedByTheSandboxRoot(t *testing.T) {
	t.Parallel()
	// Remote.Sum reads no field of its adapter: the zero one sums.
	remote := new(git.Git)
	setup := contracttest.SandboxSetup{
		Sandbox: sandbox.New(sandbox.Config{Dir: t.TempDir()}),
		Files: func(sc model.Scratch) ([]string, bool) {
			_, err := os.Stat(filepath.FromSlash(sc.Dir))
			return nil, err == nil
		},
	}
	contracttest.SandboxSum(t, setup, remote, func(files []model.File) string {
		dir := t.TempDir()
		for _, f := range files {
			at := filepath.Join(dir, filepath.FromSlash(f.Path))
			if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o700), os.WriteFile(at, f.Data, 0o600)); err != nil {
				t.Fatal(err)
			}
		}
		sum, err := remote.Sum(t.Context(), model.Root(filepath.ToSlash(dir)))
		if err != nil {
			t.Fatal(err)
		}
		return sum
	})
}
