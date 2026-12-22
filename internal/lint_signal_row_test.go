package internal

// The depguard row of gragas's own on the stop signal (P2): nothing under cmd/
// imports os/signal, since the signal is ui.Execute's. The row is in
// lint/project.yml's layer-rows text, rendered into .golangci.yml. No row bans
// a Charm package, which any package may import.

import (
	"maps"
	"os/exec"
	"strings"
	"testing"
)

// signalRowPlants is a module with a plant of the row, os/signal under cmd/, and
// its controls: the same import elsewhere, and imports of Charm packages. The
// Charm modules are stand-ins that replace directives point at, so the module
// builds with no network.
func signalRowPlants(config string) map[string]string {
	stubs := map[string]string{
		"charm.land/lipgloss/v2":           "lipgloss",
		"github.com/charmbracelet/x/ansi":  "ansi",
		"github.com/charmbracelet/bubbles": "bubbles",
	}
	var requires, replaces strings.Builder
	files := map[string]string{".golangci.yml": config}
	for path, pkg := range stubs {
		dir := "stub/" + strings.ReplaceAll(path, "/", "_")
		files[dir+"/go.mod"] = "module " + path + "\n\ngo 1.23.0\n"
		files[dir+"/p.go"] = "// Package " + pkg + " is a stand-in.\npackage " + pkg + "\n\n// Name is a stand-in.\nconst Name = \"x\"\n"
		version := "v0.0.0"
		if strings.HasSuffix(path, "/v2") {
			version = "v2.0.0"
		}
		requires.WriteString("\t" + path + " " + version + "\n")
		replaces.WriteString("\t" + path + " => ./" + dir + "\n")
	}
	files["go.mod"] = "module example.com/planted\n\ngo 1.23.0\n\nrequire (\n" + requires.String() + ")\n\nreplace (\n" + replaces.String() + ")\n"
	use := func(pkg, imp, name string) string {
		return "// Package " + pkg + " is a control: a Charm package may be imported.\npackage " + pkg + "\n\nimport \"" + imp + "\"\n\n// Use reads the stand-in.\nfunc Use() string { return " + name + ".Name }\n"
	}
	maps.Copy(files, map[string]string{
		"charmlip/x.go":  use("charmlip", "charm.land/lipgloss/v2", "lipgloss"),
		"charmansi/x.go": use("charmansi", "github.com/charmbracelet/x/ansi", "ansi"),
		"charmbub/x.go":  use("charmbub", "github.com/charmbracelet/bubbles", "bubbles"),
		"tools/cmd/sig/main.go": "// Command sig is a plant: a command that reads the signal itself.\npackage main\n\n" +
			"import (\n\t\"os\"\n\t\"os/signal\"\n)\n\nfunc main() { signal.Ignore(os.Interrupt) }\n",
		"plantsig/x.go": "// Package plantsig is a control: os/signal outside cmd/ is the row's to leave.\npackage plantsig\n\n" +
			"import (\n\t\"os\"\n\t\"os/signal\"\n)\n\n// Quiet ignores the interrupt.\nfunc Quiet() { signal.Ignore(os.Interrupt) }\n",
		"plain/x.go": "// Package plain is a control: it imports nothing.\npackage plain\n\n// Is names none.\nfunc Is() string { return \"none\" }\n",
	})
	return files
}

// TestTheLintShowsASignalUnderCmdRedAndACharmImportGreen runs the pinned
// golangci-lint with the repository's own .golangci.yml over the module of
// signalRowPlants: os/signal under cmd/ is reported by its row, and no row
// reports os/signal elsewhere, a Charm package or a package that imports
// nothing.
// Planted failure: lint/project.yml drops the no-signal-in-cmd row, or widens
// its files line to all of the tree, or a row denies charm.land or
// github.com/charmbracelet.
func TestTheLintShowsASignalUnderCmdRedAndACharmImportGreen(t *testing.T) {
	t.Parallel()
	bin := pinnedLint(t)
	dir := writeModule(t, signalRowPlants(lintConfig(t)))
	out, ok := lint(t, bin, dir, exec.CommandContext(t.Context(), "golangci-lint", "run",
		"--enable-only=depguard", "--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false", "--allow-parallel-runners", "./..."))
	if ok {
		t.Fatalf("the plant is not reported:\n%s", out)
	}
	const plant = "tools/cmd/sig/main.go"
	var found bool
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.Contains(line, "(depguard)") {
			continue
		}
		if !strings.HasPrefix(line, plant) {
			t.Errorf("a control is reported: %s", line)
		}
		found = found || strings.HasPrefix(line, plant) && strings.Contains(line, "cli.process.1: ")
	}
	if !found {
		t.Errorf("the lint does not name %s by its cli.process.1 row:\n%s", plant, out)
	}
}
