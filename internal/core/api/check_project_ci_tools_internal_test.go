package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheCommandCIIsHeldToPointsAtThePlacedFile: a tool's command in CI holds
// the words of its setting, and a run line of the staged files is none; the
// name a waiver's file is held to is the tool's own, never a runner's. Risk: a
// CI run without the words takes another config and reads as enforced, or any
// script of the runner clears a tool's rules.
func TestTheCommandCIIsHeldToPointsAtThePlacedFile(t *testing.T) {
	t.Parallel()
	setting := &plugin.Setting{Argv: &plugin.SettingArgv{File: "c.json", Argv: []string{"run", "--config", "{file}"}}}
	programs := []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint"}}}
	line := func(s string) *plugin.Wiring { return &plugin.Wiring{RunLine: &s} }
	const own = "lint run --config .gragas/presets/lint/c.json"
	for name, c := range map[string]struct {
		m    plugin.Tool
		want string
	}{
		"the program and the words":   {plugin.Tool{Setting: setting, Programs: programs}, own},
		"a run line with the words":   {plugin.Tool{Setting: setting, Programs: programs, Wiring: line("go tool {tool} run --config .gragas/presets/lint/c.json ./...")}, "go tool lint run --config .gragas/presets/lint/c.json ./..."},
		"a run line without them":     {plugin.Tool{Setting: setting, Programs: programs, Wiring: line("{tool} ./...")}, own},
		"a run line of the staged":    {plugin.Tool{Setting: setting, Programs: programs, Wiring: line("{tool} --staged")}, ""},
		"a run line and no setting":   {plugin.Tool{Wiring: line("{tool} ./...")}, "lint ./..."},
		"neither run line nor words":  {plugin.Tool{Programs: programs}, ""},
		"words and no program to run": {plugin.Tool{Setting: setting}, ""},
	} {
		if got, _ := commandInCI("lint", c.m, runWords{}, strings.Clone); got != c.want {
			t.Errorf("%s: commandInCI = %q, want %q", name, got, c.want)
		}
	}
	runner := plugin.Tool{Programs: programs, Wiring: line("npx {tool} .")}
	got, _ := commandInCI("linter", runner, runWords{}, strings.Clone)
	if name := ownName("linter", runner); got != "npx linter ." || name != "lint" {
		t.Errorf("behind a runner: commandInCI = %q and ownName = %q, want \"npx linter .\" and \"lint\"", got, name)
	}
	if name := ownName("linter", plugin.Tool{}); name != "linter" {
		t.Errorf("with no program: ownName = %q, want the tool's", name)
	}
	vet := ownName("go-vet", plugin.Tool{Programs: []plugin.Program{{Found: &plugin.ProgramFound{ID: "go"}}}, Wiring: line("go vet ./...")})
	for text, want := range map[string]bool{"go vet ./...": true, "\tgo  vet\n": true, "go test ./...": false, "cargo vet": false, "go vetting": false} {
		if got := project.NamesTool(text, vet); got != want {
			t.Errorf("NamesTool(%q, %q) = %v, want %v", text, vet, got, want)
		}
	}
}
