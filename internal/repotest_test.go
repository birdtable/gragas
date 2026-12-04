package internal

import (
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// The helpers internal shares with internal/repo/<group> live in internal/repo/repotest, which
// takes the module's root from its caller; these give them their old names here, so no test
// changed when its group moved out (gragas#2648).

func toolPin(doc *ordered.Map, id string) (says string, sums []string, err error) {
	return repotest.ToolPin(doc, id)
}

func builtPinned(bin string) error { return repotest.BuiltPinned(root, bin) }

func sumPinned(bin string, sums []string) error { return repotest.SumPinned(bin, sums) }

func runTask(t *testing.T, name string, settings ...string) (string, bool) {
	t.Helper()
	return repotest.RunTaskFrom(t, root, configtest.Inherited(), "", name, settings...)
}

func runTaskFrom(t *testing.T, taskfile, name string, settings ...string) (string, bool) {
	t.Helper()
	return repotest.RunTaskFrom(t, root, configtest.Inherited(), taskfile, name, settings...)
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	repotest.CopyTree(t, root, from, to)
}

func inheritedPath() string { return repotest.InheritedPath(configtest.Inherited()) }

func appendTo(t *testing.T, dir, rel, text string) {
	t.Helper()
	repotest.AppendTo(t, dir, rel, text)
}

func varLine(task, name string) string { return repotest.VarLine(task, name) }

func gateBinary(t *testing.T, abs string) string {
	t.Helper()
	return repotest.GateBinary(t, abs, configtest.Inherited())
}

func toolchainPin(t *testing.T) string {
	t.Helper()
	return repotest.ToolchainPin(t, root)
}

func modToolchain(mod string) (string, bool) { return repotest.ModToolchain(mod) }

func pinnedPath(t *testing.T, name string) string {
	t.Helper()
	return repotest.PinnedPath(t, root, configtest.Inherited(), name)
}

func pinnedTask(t *testing.T) string {
	t.Helper()
	return repotest.PinnedTask(t, root, configtest.Inherited())
}

func goEXE(t *testing.T) string {
	t.Helper()
	return repotest.GoEXE(t, configtest.Inherited())
}

const fakeTool = repotest.FakeTool
