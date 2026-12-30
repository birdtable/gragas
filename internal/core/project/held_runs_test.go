package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const heldHook = ".husky/pre-commit"

// heldIn judges one check of command, wired in the hook script of files.
func heldIn(t *testing.T, files map[string]string, command string) project.HeldVerdict {
	t.Helper()
	h := model.HeldCheck{Rule: "a.b.1", Command: command, Wired: model.HeldWired{File: heldHook}}
	return ciWords(t).JudgeHeld(heldFiles(files), []model.HeldCheck{h}, func(string) project.Seat { return project.Seat{} })
}

func wantHeld(t *testing.T, name string, got project.HeldVerdict) {
	t.Helper()
	if len(got.Faults) != 0 || !slices.Equal(got.Held, []string{"a.b.1"}) {
		t.Errorf("%s: %+v, want the rule held", name, got)
	}
}

func wantFault(t *testing.T, name string, got project.HeldVerdict, fault string) {
	t.Helper()
	if len(got.Held) != 0 || len(got.Faults) != 1 || !strings.Contains(got.Faults[0].Msg, fault) {
		t.Errorf("%s: %+v, want the one fault %q", name, got, fault)
	}
}

// TestACommandHoldsOnlyWhereItsFailingCounts: the texts of an entry in which
// the command's failing ends the entry, and those in which it is lost.
// Risk: a rule counted as held by a command whose failing nothing sees.
func TestACommandHoldsOnlyWhereItsFailingCounts(t *testing.T) {
	t.Parallel()
	const own, tail, skipped, last, unread = "at the start of a line of its own", "what follows it", "a line before it", "set -e", "cannot read"
	for _, c := range []struct{ name, text, fault string }{
		{"alone", "npm run authz", ""},
		{"closed", "npm run authz;", ""},
		{"with more after it", "npm run authz && tsc", ""},
		{"with a comment", "  npm run authz\t# the rule\n", ""},
		{"last of its hook", "#!tools/sh\nfiles=$(git diff --name-only; true)\n\nnpm run authz\n# end\n", ""},
		{"set -e before more", "set -e\nnpm run authz\necho done\n", ""},
		{"set -eu", "set -eu\nnpm run authz\necho done\n", ""},
		{"set -euo pipefail", "#!tools/env bash\nset -euo pipefail\nnpm run authz\necho done\n", ""},
		{"set -o errexit", "set -o errexit\nnpm run authz\necho done\n", ""},
		{"sh -e on the first line", hookStart(t, "sh-e") + "\nnpm run authz\necho done\n", ""},
		{"bash -e through env", "#!tools/env bash -e\nnpm run authz\necho done\n", ""},
		{"sh -u on the first line", hookStart(t, "sh-u") + "\nnpm run authz\necho done\n", last},
		{"a line before that fails the hook itself", "test -d docs || exit 1\nnpm run authz\n", ""},
		{"run twice, last too", "npm run authz\nnpm run authz\n", ""},

		{"not there", "npm run other", "does not run"},
		{"with an option of gragas's check", "npm run authz --fail-on counts", "does not run"},
		{"after a tab's comment", "echo ok\t# npm run authz", "does not run"},
		{"printed", "echo npm run authz", own},
		{"never reached in its line", "false && npm run authz", own},
		{"turned round", "! npm run authz", own},
		{"or true", "npm run authz || true", tail},
		{"into a pipe", "npm run authz | tee log", tail},
		{"then true", "npm run authz; true", tail},
		{"in the background", "npm run authz &", tail},
		{"with more, or true", "npm run authz && tsc || true", tail},
		{"with more, then true", "npm run authz && tsc; true", tail},
		{"with other arguments", "npm run authz -- --only docs", own},
		{"into a file", "npm run authz > log", own},

		{"after exit", "exit 0\nnpm run authz\n", skipped},
		{"after a condition's exit", "[ -n \"$CI\" ] && exit 0\nnpm run authz\n", skipped},
		{"after a file that is sourced", "set -e\n. ./scripts/env.sh\nnpm run authz\n", skipped},
		{"after a file that is sourced by name", "set -e\nsource scripts/env.sh\nnpm run authz\n", skipped},
		{"after husky 8's own line", "#!tools/sh\n. \"$(dirname -- \"$0\")/_/husky.sh\"\n\nnpm run authz\n", skipped},
		{"set -e in the background", "set -e &\nnpm run authz\necho done\n", skipped},
		{"lines that end with a CR", "set -e\r\nnpm run authz\r\necho done\r\n", "carriage return"},
		{"one line that ends with a CR", "npm run authz\r\n", "carriage return"},
		{"after exec", "exec true\nnpm run authz\n", skipped},
		{"in a false if", "if false; then\nnpm run authz\nfi\n", skipped},
		{"in an if under set -e", "set -e\nif false; then\nnpm run authz\nfi\n", skipped},
		{"in a loop of a pipe", "set -e\ngit diff | while read -r f; do\nnpm run authz\ndone\n", skipped},
		{"in a group", "set -e\n{\nnpm run authz\n} || true\n", skipped},
		{"in a function", "set -e\nauthz() {\nnpm run authz\n}\n", unread},
		{"in a subshell", "set -e\n(\nnpm run authz\n) || true\n", unread},
		{"in a here document", "set -e\ncat <<END\nnpm run authz\nEND\n", unread},
		{"in a text of several lines", "set -e\necho \"\nnpm run authz\n\"\n", unread},
		{"on a line that goes on", "set -e\nfalse && \\\nnpm run authz\n", unread},
		{"after an open &&", "set -e\nfalse &&\nnpm run authz\n", unread},
		{"in another folder", "cd empty\nnpm run authz\n", skipped},
		{"after command exit", "command exit 0\nnpm run authz\n", skipped},
		{"after builtin exit", "builtin exit 0\nnpm run authz\n", skipped},
		{"after an escaped exit", "\\exit 0\nnpm run authz\n", skipped},
		{"after a quoted exit", "'exit' 0\nnpm run authz\n", skipped},
		{"set -e taken back by shopt", "set -e\nshopt -uo errexit\nnpm run authz\necho done\n", skipped},
		{"set -e taken back by setopt", "set -e\nsetopt noerrexit\nnpm run authz\necho done\n", skipped},
		{"set -e taken back by unsetopt", "set -e\nunsetopt errexit\nnpm run authz\necho done\n", skipped},
		{"after a quote gragas does not read", "echo $'a\\'; exit 0 #'\nnpm run authz\n", unread},
		{"after a line nested past reading", "x=" + strings.Repeat("$(", 65) + "a" + strings.Repeat(")", 65) + "\nnpm run authz\n", unread},
		{"a trap", "trap 'exit 0' EXIT\nnpm run authz\n", skipped},
		{"a shell that runs nothing", "set -n\nnpm run authz\n", skipped},
		{"no shell script", "#!tools/env node\n/*\nnpm run authz\n", "no shell script"},

		{"before more", "npm run authz\necho done\n", last},
		{"set -e taken back", "set -e\nset +e\nnpm run authz\necho done\n", last},
		{"set -e taken back by name", "set -e\nset +o errexit\nnpm run authz\necho done\n", last},
		{"set -e that may not run", "false && set -e\nnpm run authz\necho done\n", skipped},
		// set -e does not end a shell at a command before the last && of its line
		{"first of two under set -e", "set -e\nnpm run authz && tsc\necho done\n", last},
	} {
		files := map[string]string{heldHook: c.text, "package.json": `{"scripts": {"authz": "node authz.js"}}`}
		got := heldIn(t, files, "npm run authz")
		if c.fault == "" {
			wantHeld(t, c.name, got)
			continue
		}
		wantFault(t, c.name, got, c.fault)
	}
}

// TestTheNamedCommandIsJudgedToo: a project may name a whole line, and the
// line it names must fail when one of its commands does.
// Risk: "npm run authz || true" named as the command, and found word for word.
func TestTheNamedCommandIsJudgedToo(t *testing.T) {
	t.Parallel()
	for command, fault := range map[string]string{
		"cd . && npm run authz":                   "",
		"export CI=1 && npm run authz":            "",
		"test -z \"$(git status --porcelain)\"":   "",
		"export CI=1":                             "only sets a variable",
		"export X=$(npm run authz)":               "loses behind export",
		"readonly X=`node authz.js`":              "loses behind readonly",
		"node a.js && local X=$(node b.js)":       "loses behind local",
		"X=$(npm run authz) node b.js":            "in $( )",
		"node b.js \"$(cd . && NPM run authz)\"":  "in $( )",
		"grep -c x `task authz`":                  "in $( )",
		". ./env.sh && npm run authz":             "holds .",
		"git submodule foreach npm run authz":     "hands git",
		"git submodule \"foreach\" npm run authz": "hands git",
		"git bisect run npm run authz":            "hands git",
		"git rebase --exec 'npm run authz' main":  "hands git",
		"git rebase --exec='npm run authz' main":  "hands git",
		"git rebase --exe 'npm run authz' main":   "hands git",
		"git rebase -x 'npm run authz' main":      "hands git",
		"git rebase -ix 'npm run authz' main":     "hands git",
		"git -c alias.x='!npm run authz' x":       "hands git",
		"git -c \"Alias.x=!npm run authz\" x":     "hands git",
		"git -c user.name=x status":               "",
		"git rebase main":                         "",
		"node -e 'a | b; c'":                      "",
		"npm run authz || true":                   "||",
		"sh -c 'npm run authz || true'":           "||",
		"npm run authz | tee log":                 "only && may join",
		"npm run authz; true":                     "only && may join",
		"true":                                    "true",
		"npm run authz && echo ok":                "echo",
		"npm run authz\ntrue":                     "one line",
		"grep 'x":                                 "cannot read",
		"npm run authz && exit 0 && node all.js":  "exit",
	} {
		files := map[string]string{heldHook: command + "\n", "package.json": `{"scripts": {"authz": "node authz.js"}}`}
		if fault == "" {
			wantHeld(t, command, heldIn(t, files, command))
			continue
		}
		wantFault(t, command, heldIn(t, files, command), fault)
	}
}

// TestTheScriptOrTaskACommandCallsIsJudged: one step down, the script or the
// task must be there and be able to fail.
// Risk: a rule held by a script that is empty or always passes.
func TestTheScriptOrTaskACommandCallsIsJudged(t *testing.T) {
	t.Parallel()
	script := func(text string) map[string]string {
		return map[string]string{"package.json": `{"scripts": {"authz": "` + text + `", "test": "` + text + `"}}`}
	}
	task := func(text string) map[string]string {
		return map[string]string{"Taskfile.yml": "tasks:\n  authz:\n" + text}
	}
	for _, c := range []struct {
		name, command string
		files         map[string]string
		fault         string
	}{
		{"a script", "npm run authz", script("node authz.js"), ""},
		{"a script of two", "pnpm run authz", script("node build.js && node authz.js"), ""},
		{"a script with an environment", "CI=1 npm run authz", script("node authz.js"), ""},
		{"npm test", "npm test", script("node authz.js"), ""},
		{"a program and no script", "yarn authz", map[string]string{"package.json": `{}`}, ""},
		{"or true", "npm run authz", script("node authz.js || true"), "||"},
		{"true", "yarn run authz", script("true"), "true"},
		{"empty", "bun run authz", script(""), "empty"},
		{"a script with an environment, true", "CI=1 npm run authz", script("true"), "true"},
		{"npm test, true", "npm test", script("true"), "true"},
		{"npm test, none", "npm test", map[string]string{"package.json": `{}`}, "has no script test"},
		{"yarn's short form, true", "yarn authz", script("true"), "true"},
		{"then true", "npm run authz", script("node authz.js; true"), "only && may join"},
		{"into a pipe", "npm run authz", script("node authz.js | tee log"), "only && may join"},
		{"then echo", "npm run authz", script("node authz.js && echo ok"), "echo"},
		{"the second of the line", "tsc && npm run authz", script("true"), "true"},

		{"a quoted npm, true", "\"npm\" run authz", script("true"), "true"},
		{"a task", "task authz", task("    cmds: [echo start, node authz.js]\n"), ""},
		{"a task written short", "task authz", map[string]string{"Taskfile.yaml": "tasks:\n  authz: node authz.js\n"}, ""},
		{"no Taskfile", "task authz", map[string]string{}, "no Taskfile at the root"},
		{"a dist Taskfile", "task authz", map[string]string{"Taskfile.dist.yml": "tasks:\n  authz: node authz.js\n"}, ""},
		{"a Taskfile before its dist", "task authz", map[string]string{"taskfile.yaml": "tasks:\n  authz: 'true'\n", "Taskfile.dist.yml": "tasks:\n  authz: node authz.js\n"}, "can fail"},
		{"a task of Windows' name", "task.exe authz", task("    cmds: ['true']\n"), "can fail"},
		{"a task in other letters", "Task authz", task("    cmds: ['true']\n"), "can fail"},
		{"a task that sets a variable first", "task authz", task("    cmds: [export CI=1, node authz.js]\n"), ""},
		{"a task that loses a result", "task authz", task("    cmds: ['export X=$(node authz.js)']\n"), "can fail"},
		{"a task that loses a call's result", "task authz", task("    cmds: ['X=$(npm run authz)', node b.js]\n"), "in $( )"},
		{"a script that loses a result", "npm run authz", script("export X=$(node authz.js)"), "loses behind export"},
		{"pnpm with a package.yaml", "pnpm authz", map[string]string{"package.yaml": "scripts: {authz: 'true'}\n"}, "no package.json at the root"},
		{"pnpm with a package.json5", "pnpm authz", map[string]string{"package.json5": "{scripts: {authz: 'true'}}\n"}, "no package.json at the root"},
		{"a file named as a tool", "lint-lock --path yarn.lock", map[string]string{"yarn.lock": ""}, ""},
		{"a program of the project named as a tool", "./tools/task.sh authz", map[string]string{"tools/task.sh": ""}, ""},
		{"a tool with an ending and no such file", "env task.cmd authz", map[string]string{}, "through env"},
		{"a search by another name", "grep.sh npm run authz", map[string]string{}, "through grep"},
		{"a file read in $( )", "test -n \"$(cat yarn.lock)\"", map[string]string{}, ""},
		{"a tool with an ending in $( )", "test -n \"$(npm.cmd run authz)\"", map[string]string{}, "in $( )"},
		{"a file bun runs", "bun ./authz.ts", map[string]string{"package.json": `{}`}, ""},
		{"a file bun runs as a script", "bun run ./authz.ts", map[string]string{"package.json": `{}`}, "has no script"},
		{"no task", "task other", task("    cmds: [node authz.js]\n"), "has no task other"},
		{"a task of an included file", "task docs:check", map[string]string{"Taskfile.yml": "includes: {docs: docs}\ntasks: {}\n"}, "no included Taskfile and no alias"},
		{"a task that calls others alone", "task authz", task("    cmds: [{task: other}]\n"), "does not read a call of another task"},
		{"the default task", "task", task("    cmds: [node authz.js]\n"), "has no task default"},
		{"a task that passes", "task authz", task("    cmds: [echo start, 'true']\n"), "runs no command of its own that can fail"},
		{"a task that runs none", "task authz", task("    desc: node authz.js\n"), "runs no command of its own that can fail"},
		{"a task, or true", "task authz", task("    cmds: [node authz.js || true]\n"), "||"},
		{"a task looked at, not run", "task --dry authz", task("    cmds: [node authz.js]\n"), "--dry"},
	} {
		c.files[heldHook] = c.command + "\n"
		got := heldIn(t, c.files, c.command)
		if c.fault == "" {
			wantHeld(t, c.name, got)
			continue
		}
		wantFault(t, c.name, got, c.fault)
	}
}

// TestAHeldReadingHoldsWhatWasRead: the texts a held rule stands on.
// Risk: a change to one of them that a later reader of the record cannot see.
func TestAHeldReadingHoldsWhatWasRead(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		heldHook:       "npm run authz && task docs\n",
		"package.json": `{"scripts": {"authz": "node authz.js"}}`,
		"Taskfile.yml": "tasks:\n  docs:\n    cmds: [node a.js, node b.js]\n",
	}
	h := model.HeldCheck{Rule: "a.b.1", Command: "npm run authz && task docs", Wired: model.HeldWired{File: heldHook}}
	got, err := ciWords(t).ReadHeld(heldFiles(files), h)
	if err != nil {
		t.Fatal(err)
	}
	if got.Entry != files[heldHook] || !slices.Equal(got.Followed, []string{"node authz.js", "node a.js", "node b.js"}) {
		t.Errorf("read %+v, want the hook's text, the script's and the task's", got)
	}
}

// TestACommandTurnedRoundCountsOnlyAsTheLastLine: set -e ends no shell at a
// command that starts with !, and a check turned round passes where it fails.
// Risk: a rule held by "! npm run authz", which is green when the check is red.
func TestACommandTurnedRoundCountsOnlyAsTheLastLine(t *testing.T) {
	t.Parallel()
	const grep = "! grep -rn debugger src"
	for _, c := range []struct{ name, command, text, script, fault string }{
		{"the last line", grep, grep + "\n", "", ""},
		{"the last line under set -e", grep, "set -e\necho start\n" + grep + "\n", "", ""},
		{"before more under set -e", grep, "set -e\n" + grep + "\necho done\n", "", "set -e"},
		{"before more", grep, grep + "\necho done\n", "", "set -e"},
		{"a script", "! npm run authz", "! npm run authz\n", "node authz.js", "npm with !"},
		{"the second of a line", "tsc && ! CI=1 yarn authz", "tsc && ! CI=1 yarn authz\n", "node authz.js", "yarn with !"},
		{"a task", "! task authz", "! task authz\n", "", "task with !"},
		{"in the script", "npm run authz", "npm run authz\n", "! node authz.js", "turns a result round with !"},
		{"in the task", "task authz", "task authz\n", "", "turns a result round with !"},
	} {
		files := map[string]string{
			heldHook:       c.text,
			"package.json": `{"scripts": {"authz": "` + c.script + `"}}`,
			"Taskfile.yml": "tasks:\n  authz:\n    cmds: ['! node authz.js']\n",
		}
		got := heldIn(t, files, c.command)
		if c.fault == "" {
			wantHeld(t, c.name, got)
			continue
		}
		wantFault(t, c.name, got, c.fault)
	}
}

// TestAFaultNamesATasksCommandAndNotItsText: a finding goes into reports and
// logs, and a task's command may hold what does not belong there.
// Risk: a value written in a Taskfile, printed by every check.
func TestAFaultNamesATasksCommandAndNotItsText(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		heldHook:       "task authz\n",
		"Taskfile.yml": "tasks:\n  authz:\n    cmds: [node build.js, node authz.js --key planted || true]\n",
	}
	got := heldIn(t, files, "task authz")
	wantFault(t, "a task's second command", got, "command 2 of the task authz in Taskfile.yml")
	if strings.Contains(got.Faults[0].Msg, "planted") {
		t.Errorf("the fault prints the command's text: %s", got.Faults[0].Msg)
	}
}
