// Package tools holds the repository's checks of its pinned tools: the programs task tools
// places and builds, the presets' members that run them, and the Taskfile's hold on their
// pins. Split from internal by subject so the drain's test jobs can be sharded (gragas#2648).
package tools

import (
	"os"
	"path/filepath"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

func TestMain(m *testing.M) { os.Exit(configtest.Main(m)) }

// root is the module's root, from this package's folder.
const root = "../../.."

// read is the file at rel, a slash path under the root.
func read(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func runTask(t *testing.T, name string, settings ...string) (string, bool) {
	t.Helper()
	return repotest.RunTaskFrom(t, root, configtest.Inherited(), "", name, settings...)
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

func goEXE(t *testing.T) string {
	t.Helper()
	return repotest.GoEXE(t, configtest.Inherited())
}

func toolchainPin(t *testing.T) string {
	t.Helper()
	return repotest.ToolchainPin(t, root)
}

func pinnedPath(t *testing.T, name string) string {
	t.Helper()
	return repotest.PinnedPath(t, root, configtest.Inherited(), name)
}

func pinnedTask(t *testing.T) string {
	t.Helper()
	return repotest.PinnedTask(t, root, configtest.Inherited())
}
