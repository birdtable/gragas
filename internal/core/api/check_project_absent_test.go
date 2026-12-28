package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAPluginToolWithNoConfigIsOneFinding: a tool read through its plugin that
// has no config gives one finding, which names the rules, the names looked for
// and the folder. Risk: a new project gets a row a rule for one missing file.
// Planted: the fold left out of the plugin path.
func TestAPluginToolWithNoConfigIsOneFinding(t *testing.T) {
	t.Parallel()
	exec := strings.NewReplacer("go.errors.1", "go.errors.2", "no-eval", "no-exec", "eval(", "exec(").Replace(evalRule)
	got := astGrepCheckOf(t, goRules(evalRule, exec), map[string]string{"rules/a.yml": asSet})
	findings, _ := astGrepSays(got)
	want := "sgconfig.yml: go.errors.1 (ast-grep): there is no sgconfig.yml: check looks for sgconfig.yml or sgconfig.yaml" +
		" at the root of the repository, so 2 rules are not held: go.errors.1 (no-eval), go.errors.2 (no-exec)"
	if len(findings) != 1 || findings[0] != want {
		t.Errorf("findings = %q", findings)
	}
}

// TestAMissingConfigNamesThePackagesFoldersLookedIn: where a package with no
// config of its own is held to the root's, the finding says both places, and
// the fix of one rule asks for no row of another. Risk: a config in a
// package's folder is thought never looked for. Planted: the root alone said.
func TestAMissingConfigNamesThePackagesFoldersLookedIn(t *testing.T) {
	t.Parallel()
	const where = " at the root of the repository and in the folder of each package held to it, so 1 rule is not held: "
	manifest := jsonLine("format: 1\nparts: [go]\n")
	w, l := kindsProject(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"pkg/.gragas/manifest.json": manifest})
	byRow, err := checkIn(t, w, l, packages())
	if err != nil {
		t.Fatal(err)
	}
	byPlugin := astGrepCheckOf(t, goRules(evalRule), map[string]string{"rules/a.yml": asSet, "pkg/.gragas/manifest.json": manifest})
	// of two packages, one has a config of its own: its folder is held to that
	w, l = kindsProject(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{
		"pkg/.gragas/manifest.json": manifest, "own/.gragas/manifest.json": manifest,
		"own/Taskfile.yml": "version: '3'\ntasks:\n  gate:\n    cmds: ['true']\n",
	})
	rowOfTwo, err := checkIn(t, w, l, packages())
	if err != nil {
		t.Fatal(err)
	}
	pluginOfTwo := astGrepCheckOf(t, goRules(evalRule), map[string]string{
		"rules/a.yml": asSet, "pkg/.gragas/manifest.json": manifest, "own/.gragas/manifest.json": manifest,
		"own/sgconfig.yml": "ruleDirs: [rules]\n", "own/rules/a.yml": asSet,
	})
	for name, got := range map[string]model.ProjectCheck{"a tool read by its row": byRow, "a tool read by its plugin": byPlugin,
		"a row, of two packages": rowOfTwo, "a plugin, of two packages": pluginOfTwo} {
		found := ofKind(got, model.GateToolConfig)
		if len(found) != 1 || !strings.Contains(found[0].Msg, where) || strings.Contains(found[0].Fix, "one like it") {
			t.Errorf("%s: findings = %+v", name, found)
		}
	}
}
