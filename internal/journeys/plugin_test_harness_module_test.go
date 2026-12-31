package journeys

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestPluginTestPassesAHarnessWhoseModuleIsAnEmptyGoProgram: an author's
// harness module is a Go program whose main does nothing, built as the design
// names (GOOS=wasip1 GOARCH=wasm go build -trimpath), and plugin test ends done
// on it. Such a module starts Go's runtime, which the modules written by hand
// do not. It builds a WebAssembly module, so it runs on a hosted runner alone.
//
// Risk: C5 or C26 refuses what Go's runtime imports or does on its own, and no
// harness written in Go passes.
func TestPluginTestPassesAHarnessWhoseModuleIsAnEmptyGoProgram(t *testing.T) {
	t.Parallel()
	source := testenv.TempDir(t)
	put(t, source, map[string]string{
		"go.mod":  "module empty\n",
		"main.go": "package main\n\nfunc main() {}\n",
	})
	c := exec.CommandContext(t.Context(), "go", "build", "-trimpath", "-buildvcs=false", "-o", "plugin.wasm", ".")
	c.Dir, c.Env = source, append(configtest.Inherited(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0", "GOWORK=off")
	if said, err := c.CombinedOutput(); err != nil {
		t.Fatalf("could not build the empty program: %v\n%s", err, said)
	}
	module, err := os.ReadFile(filepath.Join(source, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}

	project := testenv.TempDir(t)
	const bundle = "plugins/fixture/1.0.0/"
	put(t, project, map[string]string{bundle + "plugin.json": harnessBundle(string(module)), bundle + "plugin.wasm": string(module)})
	// exit code 0 is all six passed: one that fails or is not run ends another way
	ends(t, "plugin test", pluginRun(t, project, "80", "plugins/fixture/1.0.0"), 0, "a harness plugin")
}
