package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestALineIsReadAsTheShellReadsIt: a hook in which gragas and the shell could
// take a word, a comment or a substitution to end at another place.
// Risk: a rule held by a line the shell never comes to, or reads as text.
func TestALineIsReadAsTheShellReadsIt(t *testing.T) {
	t.Parallel()
	const skipped, unread, unnamed = "a line before it", "cannot read", "cannot name"
	for _, c := range []struct{ name, text, fault string }{
		{"a sound substitution", "set -e\nx=$(git rev-parse HEAD)\nnpm run authz\necho done\n", ""},
		{"a sound expansion", "set -e\necho \"${x##*/} ${#x} `date -u` $# a#b\" \"$(echo \"${x#a}\" '# )')\"\nnpm run authz\necho done\n", ""},
		{"a variable with a blank", "X=\"a b\" node start.js\nnpm run authz\n", ""},
		{"a test", "[ -d docs ] || exit 1\nnpm run authz\n", ""},

		{"a sum in the old form", "echo $[ 1 #]; exit 0\nnpm run authz\n", unread},
		{"a brace in an expansion", "set -e\necho ${x:-{}\nnpm run authz\necho done\n", unread},
		{"a pattern as the command", "e*t 0\nnpm run authz\n", unnamed},
		{"a # after an escaped blank", "echo \\ #; exit 0\nnpm run authz\n", skipped},
		{"a # after an escaped ;", "echo \\;#; exit 0\nnpm run authz\n", skipped},
		{"a # after a quote", "echo ' '#; exit 0\nnpm run authz\n", skipped},
		{"a # after a redirection", "echo a >#; exit 0\nnpm run authz\n", unread},
		{"a comment in a substitution", "set -e\nx=$(true # )\nnpm run authz\ntrue)\necho done\n", unread},
		{"a here document in a substitution", "set -e\nx=$(cat <<EOT)\nnpm run authz\nEOT\necho done\n", unread},
		{"a comment in backticks", "set -e\nx=`true # `\nnpm run authz\necho done\n", unread},
		{"a case in a substitution", "set -e\nx=$(case a in a) true #\nnpm run authz\n;; esac)\necho done\n", unread},
		{"a substitution cut by a backtick", "x=`echo $(`; exit 0; echo `)`\nnpm run authz\n", skipped},
		{"an open expansion", "set -e\necho ${x:-\nnpm run authz\n}\necho done\n", unread},
		{"an open expansion in quotes", "set -e\necho \"${x:-\"\nnpm run authz\n\"}\"\necho done\n", unread},
		{"a variable as the command", "x=exit\n$x 0\nnpm run authz\n", unnamed},
		{"a substitution as the command", "$(echo exit) 0\nnpm run authz\n", unnamed},
		{"braces as the command", "{exit,0}\nnpm run authz\n", unnamed},
		{"a redirection first", ">log exit 0\nnpm run authz\n", unnamed},
		{"time", "time exit 0\nnpm run authz\n", skipped},
		{"exit after a variable with a blank", "X=\"a b\" exit 0\nnpm run authz\n", skipped},
		{"exit after a variable of a substitution", "X=$(date -u) exit 0\nnpm run authz\n", skipped},
		{"a shell with other words", "#!tools/zsh\nnpm run authz\n", "no shell script"},
	} {
		files := map[string]string{heldHook: c.text, "package.json": `{"scripts": {"authz": "node authz.js"}}`}
		got := heldIn(t, files, "npm run authz")
		if c.fault == "" {
			wantHeld(t, c.name, got)
			continue
		}
		wantFault(t, c.name, got, c.fault)
	}
	for _, line := range []string{"npm ci || npm run authz", "npm ci | npm run authz", "npm ci & npm run authz", "npm ci; npm run authz"} {
		files := map[string]string{heldHook: line + "\n", "package.json": `{"scripts": {"authz": "node authz.js"}}`}
		wantFault(t, line, heldIn(t, files, "npm ci && npm run authz"), "word for word")
	}
}

// TestNothingBeforeAScriptsNameHidesIt: a script that always passes is seen
// however the command that runs it is written.
// Risk: a prefix any project can write, which switches the step down off.
func TestNothingBeforeAScriptsNameHidesIt(t *testing.T) {
	t.Parallel()
	const all = `{"scripts": {"authz": "%", "test": "%", "start": "%", "stop": "%", "restart": "%"}}`
	fill := func(text string) string {
		out := ""
		for _, r := range all {
			if r == '%' {
				out += text
				continue
			}
			out += string(r)
		}
		return out
	}
	for _, command := range []string{
		"cd . && npm run authz", "NPM run authz", "npm.cmd run authz", "bin/npm.PS1 run authz", "Pnpm.exe authz", "npm run -s authz", "npm run authz --silent", "npm run authz -- --all",
		"npm rum authz", "npm urn authz", "npm run-script authz", "npm t", "npm tst", "npm start", "npm stop", "npm restart", "npm cit", "npm it",
		"pnpm authz", "pnpm rum authz", "pnpm t", "yarn authz --all", "yarn run authz", "bun run authz", "bin/npm run authz",
		"X=\"a b\" npm run authz", "X=$(date -u) npm run authz", "npm \"run\" 'authz'", "npm ci --ignore-scripts && npm run authz",
		"npm run authz -- $x --prefix docs", "npm run authz >log 2>&1", "grep -rn task docs && npm run authz",
	} {
		files := map[string]string{heldHook: command + "\n", "package.json": fill("node authz.js")}
		wantHeld(t, command, heldIn(t, files, command))
		files["package.json"] = fill("true")
		wantFault(t, command+", true", heldIn(t, files, command), "never fails")
		files["package.json"] = fill(`X=\"a b\" true`)
		wantFault(t, command+", true behind a variable", heldIn(t, files, command), "never fails")
		files["package.json"] = fill("x=1")
		wantFault(t, command+", a variable alone", heldIn(t, files, command), "runs no command")
	}
	for command, fault := range map[string]string{
		"npm --prefix . run authz":         "option",
		"npm run --prefix docs authz":      "option",
		"npm run authz --prefix docs":      "option",
		"npm run authz --help":             "option",
		"pnpm --filter a run authz":        "option",
		"yarn --cwd docs authz":            "option",
		"yarn workspace a authz":           "workspace",
		"pnpm recursive run authz":         "recursive",
		"npm run":                          "names no script",
		"npm tes":                          "tes",
		"npm runScript authz":              "runScript",
		"npm run authz $x":                 "write --",
		"npm exec npm run authz":           "through npm",
		"npm exe npm run authz":            "in full",
		"npm run authz &>log":              "in the background",
		"npm $x authz":                     "cannot name",
		"npm >log run authz":               "cannot name",
		"$x run authz":                     "cannot name",
		"cd \"$x\" && npm run authz":       "cd",
		"cd - && npm run authz":            "cd",
		"cd docs && npm run authz":         "no package.json in docs",
		"cd docs && yarn authz":            "no package.json in docs",
		"cd docs && task authz":            "no Taskfile in docs",
		"\"tools\\npm.cmd\" run authz":     "cannot name",
		"tools\\\\npm.cmd run authz":       "cannot name",
		"env NPM.cmd run authz":            "through env",
		"BASH.exe -c 'npm run authz'":      "-c",
		"cd ../other && npm run authz":     "cd",
		"cd docs extra && npm run authz":   "cd",
		"pushd && task authz":              "cd",
		"env CI=1 npm run authz":           "through env",
		"npx yarn authz":                   "through npx",
		"sh -c 'npm run authz'":            "-c",
		"time npm run authz":               "time",
		"! X=\"a b\" npm run authz":        "with !",
		"task --taskfile docs/T.yml authz": "--taskfile",
	} {
		files := map[string]string{heldHook: command + "\n", "package.json": fill("node authz.js"), "Taskfile.yml": "tasks: {authz: node authz.js}\n"}
		wantFault(t, command, heldIn(t, files, command), fault)
	}
}

// TestACalledFileIsTheOneTheCommandWouldRead: git and lefthook start a hook at
// the root, and npm and task look for their file in the folder they are called
// from first.
// Risk: a sound script beside the hook, judged for the one that runs.
func TestACalledFileIsTheOneTheCommandWouldRead(t *testing.T) {
	t.Parallel()
	const good, bad = `{"scripts": {"authz": "node authz.js", "gate": "npm run authz"}}`, `{"scripts": {"authz": "true", "gate": "npm run authz"}}`
	for _, c := range []struct {
		name, command string
		wired         model.HeldWired
		files         map[string]string
		fault         string
	}{
		{"a package beside the hook", "npm run authz", model.HeldWired{File: ".husky/pre-push"}, map[string]string{".husky/pre-push": "npm run authz\n", ".husky/package.json": good, "package.json": bad}, "never fails"},
		{"a Taskfile beside the hook", "task x", model.HeldWired{File: ".githooks/pre-push"}, map[string]string{".githooks/pre-push": "task x\n", ".githooks/Taskfile.yml": "tasks: {x: node a.js}\n", "Taskfile.yml": "tasks: {x: 'true'}\n"}, "can fail"},
		{"a package beside a lefthook file", "npm run authz", model.HeldWired{File: "svc/lefthook.yml", Name: "pre-push"}, map[string]string{"svc/lefthook.yml": "pre-push: {jobs: [{run: npm run authz}]}\n", "svc/package.json": good, "package.json": bad}, "below the root"},
		{"a package beside a workflow", "npm run authz", model.HeldWired{File: heldFlow, Name: "lint"}, map[string]string{heldFlow: "on: push\njobs: {lint: {runs-on: ubuntu-latest, steps: [{run: npm run authz}]}}\n", ".github/workflows/package.json": good, "package.json": bad}, "never fails"},
		{"a wired package script", "npm run authz", model.HeldWired{File: "svc/package.json", Name: "gate"}, map[string]string{"svc/package.json": good, "package.json": bad}, "nothing starts script gate"},
		{"the folder after cd", "cd svc && npm run authz", model.HeldWired{File: heldHook}, map[string]string{heldHook: "cd svc && npm run authz\n", "svc/package.json": bad, "package.json": good}, "never fails"},
		{"a sound folder after cd", "cd svc && npm run authz", model.HeldWired{File: heldHook}, map[string]string{heldHook: "cd svc && npm run authz\n", "svc/package.json": good, "package.json": bad}, ""},
		{"a program named cd", "tools/cd svc && npm run authz", model.HeldWired{File: heldHook}, map[string]string{heldHook: "tools/cd svc && npm run authz\n", "svc/package.json": good, "package.json": bad}, "never fails"},
		{"none in the folder after cd", "cd svc/a && npm run authz", model.HeldWired{File: heldHook}, map[string]string{heldHook: "cd svc/a && npm run authz\n", "svc/package.json": good, "package.json": good}, "no package.json in svc/a"},
		{"a package.yaml in the folder after cd", "cd svc && pnpm run authz", model.HeldWired{File: heldHook}, map[string]string{heldHook: "cd svc && pnpm run authz\n", "svc/package.yaml": "scripts: {authz: 'true'}\n", "package.json": good}, "no package.json in svc"},
		{"a dist Taskfile in the folder after cd", "cd svc && task x", model.HeldWired{File: heldHook}, map[string]string{heldHook: "cd svc && task x\n", "svc/Taskfile.dist.yml": "tasks: {x: 'true'}\n", "Taskfile.yml": "tasks: {x: node a.js}\n"}, "can fail"},
		{"a lefthook file with CRLF line ends", "npm run authz", model.HeldWired{File: "lefthook.yml", Name: "pre-push"}, map[string]string{"lefthook.yml": "pre-push:\r\n  jobs:\r\n    - run: |\r\n        set -e\r\n        npm run authz\r\n        echo done\r\n", "package.json": good}, ""},
	} {
		h := model.HeldCheck{Rule: "a.b.1", Command: c.command, Wired: c.wired}
		got := ciWords(t).JudgeHeld(heldFiles(c.files), []model.HeldCheck{h}, func(string) project.Seat { return project.Seat{} })
		if c.fault == "" {
			wantHeld(t, c.name, got)
			continue
		}
		wantFault(t, c.name, got, c.fault)
	}
}
