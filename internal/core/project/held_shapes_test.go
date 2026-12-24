package project_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// shapeFlow is a workflow whose one job, of the id job, runs the command.
func shapeFlow(job, run string) string {
	return "on: [push, pull_request]\njobs:\n  " + job + ":\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v5\n      - run: " + run + "\n"
}

// TestTheShapesAProjectWiresItsChecksInHold: each way a project's own checks
// are commonly wired holds its rule, and stops holding it when any one of its
// places lets the command fail and passes.
// Risk: a change to the reading that drops a shape projects write today.
func TestTheShapesAProjectWiresItsChecksInHold(t *testing.T) {
	t.Parallel()
	const (
		hook   = ".githooks/pre-push"
		lef    = "lefthook.yml"
		flow   = ".github/workflows/ci.yml"
		gateSh = "./scripts/gate.sh"
	)
	entry := func(command, file, name string) model.HeldCheck {
		return model.HeldCheck{Rule: "a.b.1", Command: command, Wired: model.HeldWired{File: file, Name: name}}
	}
	for name, c := range map[string]struct {
		files  map[string]string
		checks []model.HeldCheck
		// follows is a text of the script the command calls, where it calls one
		follows string
	}{
		"one command in a hook and in a job": {
			files:   map[string]string{lef: "pre-commit:\n  commands:\n    gate:\n      run: npm run gate\n", flow: shapeFlow("gate", "npm run gate"), "package.json": `{"scripts": {"gate": "node gate.js"}}`},
			checks:  []model.HeldCheck{entry("npm run gate", lef, "pre-commit"), entry("npm run gate", flow, "gate")},
			follows: "node gate.js",
		},
		"a job of lefthook before a push": {
			files:   map[string]string{lef: "pre-push:\n  jobs:\n    - run: npm run gate\n", "package.json": `{"scripts": {"gate": "node gate.js"}}`},
			checks:  []model.HeldCheck{entry("npm run gate", lef, "pre-push")},
			follows: "node gate.js",
		},
		"a hook that hands on to a script of the package": {
			files:   map[string]string{hook: "#!tools/sh\nnpm run gate\n", "package.json": `{"scripts": {"gate": "node gate.js"}}`},
			checks:  []model.HeldCheck{entry("npm run gate", hook, "")},
			follows: "node gate.js",
		},
		"a control script that a job calls": {
			files:   map[string]string{flow: shapeFlow("controls", "npm run controls"), "package.json": `{"scripts": {"controls": "node expiry.js"}}`},
			checks:  []model.HeldCheck{entry("npm run controls", flow, "controls")},
			follows: "node expiry.js",
		},
		"a tool and its subcommand in a job": {
			files:  map[string]string{flow: shapeFlow("sg", "scanner scan")},
			checks: []model.HeldCheck{entry("scanner scan", flow, "sg")},
		},
		"a job that runs the tests": {
			files:   map[string]string{flow: shapeFlow("tests", "npm run tests"), "package.json": `{"scripts": {"tests": "node run-tests.js"}}`},
			checks:  []model.HeldCheck{entry("npm run tests", flow, "tests")},
			follows: "node run-tests.js",
		},
		"one gate script, fast in the hook and full in a job": {
			files:  map[string]string{hook: "#!tools/sh\n" + gateSh + " fast\n", flow: shapeFlow("full", gateSh+" full")},
			checks: []model.HeldCheck{entry(gateSh+" fast", hook, ""), entry(gateSh+" full", flow, "full")},
		},
		"a fast gate before a push, in a strict shell": {
			files:  map[string]string{hook: "#!tools/env bash\nset -euo pipefail\n" + gateSh + " fast\necho pushed\n"},
			checks: []model.HeldCheck{entry(gateSh+" fast", hook, "")},
		},
	} {
		judge := func(files map[string]string) project.HeldVerdict {
			return ciWords(t).JudgeHeld(heldFiles(files), c.checks, func(string) project.Seat { return project.Seat{} })
		}
		if got := judge(c.files); len(got.Faults) != 0 || !slices.Equal(got.Held, []string{"a.b.1"}) {
			t.Errorf("%s: %+v, want the rule held", name, got)
		}
		for _, h := range c.checks {
			broken := maps.Clone(c.files)
			broken[h.Wired.File] = strings.Replace(broken[h.Wired.File], h.Command, h.Command+" || true", 1)
			if got := judge(broken); len(got.Held) != 0 || len(got.Faults) != 1 {
				t.Errorf("%s, %s letting it fail: %+v, want one fault and no rule held", name, h.Wired.File, got)
			}
		}
		if c.follows == "" {
			continue
		}
		read, err := ciWords(t).ReadHeld(heldFiles(c.files), c.checks[0])
		if err != nil || !slices.Equal(read.Followed, []string{c.follows}) {
			t.Errorf("%s: followed %q, %v; want %q", name, read.Followed, err, c.follows)
		}
		broken := maps.Clone(c.files)
		broken["package.json"] = strings.Replace(broken["package.json"], c.follows, c.follows+" || true", 1)
		if got := judge(broken); len(got.Held) != 0 {
			t.Errorf("%s, its script letting it fail: %+v, want no rule held", name, got)
		}
	}
}

// TestThePrepareScriptIsAStartForAnEntryThatNamesIt: the root package.json's
// prepare holds an entry that names it, where its failing counts on the line.
// Risk: a rule counted as held by a script nothing starts, or by one that
// passes when the command fails.
func TestThePrepareScriptIsAStartForAnEntryThatNamesIt(t *testing.T) {
	t.Parallel()
	const command = "npm run hooks"
	pkg := func(file, name, line string) map[string]string {
		scripts := `{"scripts": {"hooks": "node hooks.js", "` + name + `": "` + line + `"}}`
		return map[string]string{"package.json": `{"scripts": {"hooks": "node hooks.js"}}`, file: scripts}
	}
	for _, c := range []struct{ name, file, script, line, fault string }{
		{"the command", "package.json", "prepare", command, ""},
		{"after another command", "package.json", "prepare", "node first.js && " + command, "start of a line"},
		{"before a command that must pass too", "package.json", "prepare", command + " && node last.js", ""},
		{"a failing that is passed over", "package.json", "prepare", command + " || true", "hides its failing"},
		{"a later command after ;", "package.json", "prepare", command + "; node last.js", "hides its failing"},
		{"a later command after ; and exit", "package.json", "prepare", command + "; exit 0", "hides its failing"},
		{"a pipe", "package.json", "prepare", command + " | tee log", "hides its failing"},
		{"in the background", "package.json", "prepare", command + " &", "hides its failing"},
		{"under if", "package.json", "prepare", "if [ -d .git ]; then " + command + "; fi", "does not run"},
		{"after a command that may fail", "package.json", "prepare", "node first.js || " + command, "does not run"},
		{"another script", "package.json", "postinstall", command, "nothing starts script postinstall"},
		{"the script before it", "package.json", "preprepare", command, "nothing starts script preprepare"},
		{"below the root", "web/package.json", "prepare", command, "nothing starts script prepare"},
	} {
		h := model.HeldCheck{Rule: "a.b.1", Command: command, Wired: model.HeldWired{File: c.file, Name: c.script}}
		got := ciWords(t).JudgeHeld(heldFiles(pkg(c.file, c.script, c.line)), []model.HeldCheck{h}, func(string) project.Seat { return project.Seat{} })
		switch {
		case c.fault == "" && (len(got.Faults) != 0 || !slices.Equal(got.Held, []string{"a.b.1"})):
			t.Errorf("%s: %+v, want the rule held", c.name, got)
		case c.fault != "" && (len(got.Held) != 0 || len(got.Faults) != 1 || !strings.Contains(got.Faults[0].Msg, c.fault)):
			t.Errorf("%s: %+v, want the fault %q", c.name, got, c.fault)
		}
	}
}

// TestPrepareHoldsOnlyWhereAnInstallRunsIt: an .npmrc that turns scripts off,
// or a Yarn after 1, takes prepare's hold away, and nothing of the .npmrc is
// told.
// Risk: a rule counted as held by a script an install leaves out, or a token
// of the file in a report.
func TestPrepareHoldsOnlyWhereAnInstallRunsIt(t *testing.T) {
	t.Parallel()
	const marker = "made-up-value"
	const beside = "//registry.example/:_authToken=" + marker + "\n"
	h := model.HeldCheck{Rule: "a.b.1", Command: "node hooks.js", Wired: model.HeldWired{File: "package.json", Name: "prepare"}}
	judge := func(read func(string) ([]byte, error)) project.HeldVerdict {
		return ciWords(t).JudgeHeld(read, []model.HeldCheck{h}, func(string) project.Seat { return project.Seat{} })
	}
	for _, c := range []struct{ name, manager, npmrc, fault string }{
		{"a token alone", "", beside, ""},
		{"scripts left on", "", beside + "ignore-scripts=false\n", ""},
		{"a comment", "", "; ignore-scripts=true\n# ignore-scripts=true\n", ""},
		{"another key", "", "ignore-scripts-of=true\n", ""},
		{"scripts off", "", beside + "ignore-scripts=true\n", "ignore-scripts"},
		{"spaces, quotes and CR LF", "", "\ufeff \"ignore-scripts\" = 'true'\r\n" + beside, "ignore-scripts"},
		{"a lone carriage return", "", "a=b\rignore-scripts=true", "ignore-scripts"},
		{"the key alone", "", "ignore-scripts ; off\n", "ignore-scripts"},
		{"a value by a variable", "", "ignore-scripts=${" + marker + "}\n", "ignore-scripts"},
		{"off and then on", "", "ignore-scripts=true\nignore-scripts=false\n", "ignore-scripts"},
		{"npm", "npm@11.0.0", "", ""},
		{"the first Yarn", "yarn@1.22.22", "", ""},
		{"a later Yarn", "yarn@4.6.0", "", "Yarn after 1"},
		{"Yarn 10", "yarn@10.0.0", "", "Yarn after 1"},
	} {
		pkg := `{"scripts": {"prepare": "node hooks.js"}}`
		if c.manager != "" {
			pkg = `{"packageManager": "` + c.manager + `", "scripts": {"prepare": "node hooks.js"}}`
		}
		got := judge(heldFiles(map[string]string{"package.json": pkg, ".npmrc": c.npmrc}))
		switch {
		case c.fault == "" && (len(got.Faults) != 0 || len(got.Held) != 1):
			t.Errorf("%s: %+v, want the rule held", c.name, got)
		case c.fault != "" && (len(got.Held) != 0 || len(got.Faults) != 1 || !strings.Contains(got.Faults[0].Msg, c.fault)):
			t.Errorf("%s: %+v, want the fault %q", c.name, got, c.fault)
		}
		for _, f := range got.Faults {
			if strings.Contains(f.Msg, marker) || strings.Contains(f.Msg, "registry.example") {
				t.Errorf("%s: the fault tells a line of the .npmrc", c.name)
			}
		}
	}
	files := heldFiles(map[string]string{"package.json": `{"scripts": {"prepare": "node hooks.js"}}`})
	got := judge(func(name string) ([]byte, error) {
		if name == ".npmrc" {
			return nil, errors.New(marker)
		}
		return files(name)
	})
	if len(got.Held) != 0 || len(got.Faults) != 1 || !strings.Contains(got.Faults[0].Msg, ".npmrc cannot be read") || strings.Contains(got.Faults[0].Msg, marker) {
		t.Errorf("an .npmrc that cannot be read: %+v, want a fault that tells nothing of it", got)
	}
}

// TestPrepareReadsEveryFormThatTurnsScriptsOff: each tool's own spelling of the
// setting takes prepare's hold away, and so does a key that cannot be read.
// Risk: a rule counted as held where the tool leaves the script out.
func TestPrepareReadsEveryFormThatTurnsScriptsOff(t *testing.T) {
	t.Parallel()
	const plain = `{"scripts": {"prepare": "node hooks.js"}}`
	const later = `{"packageManager": "yarn@4.6.0", "packagemanager": "npm@11.0.0", "scripts": {"prepare": "node hooks.js"}}`
	const npm, yarn, pnpm, bun = ".npmrc", ".yarnrc", "pnpm-workspace.yaml", "bunfig.toml"
	for _, c := range []struct{ name, file, text, fault string }{
		{"a comment in the key", npm, "ignore-scripts # note = true\n", "ignore-scripts"},
		{"an escape in a quoted key", npm, `"ignore\u002dscripts" = true`, "ignore-scripts"},
		{"a list's key", npm, "ignore-scripts[] = true\n", "ignore-scripts"},
		{"a key by a variable", npm, "${X} = true\n", "ignore-scripts"},
		{"quotes that do not pair", npm, `ignore-scripts="false'`, "ignore-scripts"},
		{"quoted and false", npm, `"ignore-scripts" = "false"`, ""},
		{"a registry by a variable", npm, "//${HOST}/:_authToken=x\n@a:registry=https://registry.example\nsave-exact=true\n", ""},
		{"Scripts in capitals", "package.json", `{"Scripts": {"prepare": "node hooks.js"}}`, "has no script"},
		{"packagemanager in small letters", "package.json", later, "Yarn after 1"},
		{"Yarn 1 off", yarn, "ignore-scripts true\n", "ignore-scripts"},
		{"Yarn 1 off by a flag", yarn, "--install.ignore-scripts true\n", "ignore-scripts"},
		{"Yarn 1 off, quoted", yarn, `"ignore-scripts" true`, "ignore-scripts"},
		{"Yarn 1 off, two keys", yarn, "a, ignore-scripts true\n", "ignore-scripts"},
		{"Yarn 1 off, escaped", yarn, `"ignore\u002dscripts" true`, "ignore-scripts"},
		{"a path to another Yarn", yarn, "yarn-path \".yarn/releases/yarn-4.6.0.cjs\"\n", "yarn-path"},
		{"no other Yarn", yarn, "yarn-path false\n", ""},
		{"Yarn 1 on", yarn, "# ignore-scripts true\nignore-scripts false\nregistry \"https://registry.example\"\n", ""},
		{"a later Yarn's file", ".yarnrc.yml", "nodeLinker: node-modules\n", ".yarnrc.yml"},
		{"pnpm off", pnpm, "ignoreScripts: true\n", "ignoreScripts"},
		{"pnpm off, escaped", pnpm, `"ignore\u0053cripts": true`, "ignoreScripts"},
		{"pnpm off, the other spelling", pnpm, "ignore-scripts: true\n", "ignoreScripts"},
		{"pnpm off, merged in", pnpm, "<<: {ignoreScripts: true}\n", "cannot be read"},
		{"pnpm on", pnpm, "packages:\n  - web\nignoreScripts: false\n", ""},
		{"Bun off", bun, "[install]\nignoreScripts = true\n", "ignoreScripts"},
		{"Bun off, dotted", bun, "install.ignoreScripts = true\n", "ignoreScripts"},
		{"Bun off, inline", bun, `install = { registry = "a#b", ignoreScripts = true }`, "ignoreScripts"},
		{"Bun off, escaped", bun, "[install]\n\"ignore\\u0053cripts\" = true\n", "ignoreScripts"},
		{"Bun off, after a string of three quotes", bun, "install = { registry = \"\"\"\n# \"\"\", ignoreScripts = true }\n", "ignoreScripts"},
		{"Bun off, after a literal string of three quotes", bun, "install = { registry = '''\n# ''', ignoreScripts = true }\n", "ignoreScripts"},
		{"Bun on", bun, "# ignoreScripts = true\n[install]\nignoreScripts = false # kept\n", ""},
	} {
		files := map[string]string{"package.json": plain}
		files[c.file] = c.text
		h := model.HeldCheck{Rule: "a.b.1", Command: "node hooks.js", Wired: model.HeldWired{File: "package.json", Name: "prepare"}}
		got := ciWords(t).JudgeHeld(heldFiles(files), []model.HeldCheck{h}, func(string) project.Seat { return project.Seat{} })
		switch {
		case c.fault == "" && (len(got.Faults) != 0 || len(got.Held) != 1):
			t.Errorf("%s: %+v, want the rule held", c.name, got)
		case c.fault != "" && (len(got.Held) != 0 || len(got.Faults) != 1 || !strings.Contains(got.Faults[0].Msg, c.fault)):
			t.Errorf("%s: %+v, want the fault %q", c.name, got, c.fault)
		}
	}
}

// TestPrepareOfPnpmNeedsAWorkspace: pnpm's pages say an install runs prepare of
// each project in a workspace, the root among them, and of no other project.
// Risk: a rule counted as held where no page says the script runs.
func TestPrepareOfPnpmNeedsAWorkspace(t *testing.T) {
	t.Parallel()
	h := model.HeldCheck{Rule: "a.b.1", Command: "node hooks.js", Wired: model.HeldWired{File: "package.json", Name: "prepare"}}
	files := map[string]string{"package.json": `{"packageManager": "pnpm@10.0.0", "scripts": {"prepare": "node hooks.js"}}`}
	judge := func() project.HeldVerdict {
		return ciWords(t).JudgeHeld(heldFiles(files), []model.HeldCheck{h}, func(string) project.Seat { return project.Seat{} })
	}
	if got := judge(); len(got.Held) != 0 || len(got.Faults) != 1 || !strings.Contains(got.Faults[0].Msg, "pnpm-workspace.yaml") {
		t.Errorf("pnpm with no workspace: %+v, want the fault that names the file", got)
	}
	files["pnpm-workspace.yaml"] = "packages:\n  - web\n"
	if got := judge(); len(got.Faults) != 0 || len(got.Held) != 1 {
		t.Errorf("pnpm in a workspace: %+v, want the rule held", got)
	}
}
