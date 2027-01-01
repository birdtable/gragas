package journeys

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// A project with settings of its own that follows a release with the real
// plugins and linters of its part: what init's printed steps leave of its build, what check
// names when a setting is made weaker, and what a level of report leaves.

// boxesBook is placedBook for the one part a project has, with a should rule
// beside each tool's must rules, and the tools it names: a project's release
// approves no plugin that no check of it would ask.
func boxesBook(part string) (map[string]string, []string) {
	book := placedBook()
	rule := func(part, n, strength, files, tool, entry, more string) string {
		return `{"id":"` + part + `.errors.` + n + `","statement":"Hold the key.","strength":"` + strength + `","status":"active","origin":"authored",` +
			`"files":["` + files + `"],"tags":["` + part + `","` + part + `.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
			`"bindings":[{"tool":"` + tool + `","target":"source","entry":"` + entry + `","severity":"error","rung":0,"run_point":"push"` + more + `}]}` + "\n"
	}
	tools := []string{"golangci-lint"}
	if part == "ts" {
		tools = []string{"ast-grep", "eslint", "tsc"}
		toTS := strings.NewReplacer(`"key":"go","name":"Go"`, `"key":"ts","name":"TypeScript"`, `"go"`, `"ts"`, `"go.errors"`, `"ts.errors"`,
			`"Go"`, `"TypeScript"`, `"Go errors"`, `"TypeScript errors"`)
		for _, file := range []string{"rulebook.json", "tag_relations.jsonl", "tags.jsonl"} {
			book[file] = toTS.Replace(book[file])
		}
		delete(book, "lang/go/rules/errors.jsonl")
		delete(book, "presets/golangci-lint/settings.yml")
	}
	var rows string
	for _, name := range tools {
		rows += `{"description":"` + name + `","hand_written_presets":false,"parts":[],"tool_id":"` + name + `"}` + "\n"
	}
	book["tools.jsonl"] = rows
	if part == "go" {
		book["lang/go/rules/errors.jsonl"] = rule("go", "1", "must", "**/*.go", "golangci-lint", "errcheck", "") +
			rule("go", "6", "should", "**/*.go", "golangci-lint", "unused", "")
		return book, tools
	}
	const ts = "**/*.ts"
	book["lang/ts/rules/errors.jsonl"] = rule("ts", "2", "must", ts, "tsc", "strict", `,"value":true`) +
		rule("ts", "3", "must", ts, "ast-grep", "no-console", `,"value":{"pattern":"console.log($A)"},"options":{"language":"typescript","message":"console.log is left in"}`) +
		rule("ts", "4", "must", ts, "eslint", "no-var", "") +
		rule("ts", "5", "should", ts, "eslint", "@typescript-eslint/no-explicit-any", "") +
		rule("ts", "7", "should", ts, "tsc", "noImplicitReturns", `,"value":true`) +
		rule("ts", "8", "should", ts, "eslint", "no-empty", "")
	return book, tools
}

// adopter is one project and the release it is to follow.
type adopter struct {
	dir    string
	env    map[string]string
	host   []string
	source builtSource
	built  builtRelease
}

// newAdopter releases boxesBook of part with its real plugins and commits files
// as a new project.
func newAdopter(t *testing.T, plugins, part string, files map[string]string) *adopter {
	t.Helper()
	env := ruleEnv(t)
	shortFolders(t, env)
	book, tools := boxesBook(part)
	source := builtSourceOf(t, env, book)
	for _, name := range tools {
		realApproved(t, source, plugins, name)
	}
	ends(t, "preset in the book", run(t, source.book, source.env, "preset", "--apply"), 0, "done")
	built := source.release(t, "")

	home := testenv.TempDir(t)
	golangci := filepath.Dir(realLinter(t, "golangci-lint"))
	a := &adopter{
		dir: newFolder(t), env: env, source: source, built: built,
		host: []string{"PATH=" + golangci + string(os.PathListSeparator) + os.Getenv("PATH"), homeKey + "=" + home,
			"GOTOOLCHAIN=local", "COREPACK_HOME=" + filepath.Join(home, "corepack"),
			"COREPACK_ENABLE_DOWNLOAD_PROMPT=0", "COREPACK_ENABLE_AUTO_PIN=0", "CI=true",
			"npm_config_store_dir=" + filepath.Join(home, "store")},
	}
	put(t, a.dir, files)
	// newFolder has run git init, and a second one names no branch
	gitIn(t, a.dir, env, "symbolic-ref", "HEAD", "refs/heads/main")
	commitAll(t, a.dir, env)
	return a
}

// adopt sets the project up by the steps init names: the printed lines, and
// upgrade where init says to type it. It gives what init --apply said, on one line.
func (a *adopter) adopt(t *testing.T, part string) string {
	t.Helper()
	args := []string{"init", "--kind", "project", "--rulebook", a.built.name, "--from", a.source.bare,
		"--version", a.built.version, "--tags", "part:" + part}
	// the two previews write nothing into the project, so they run side by side
	var said, plan result
	t.Run("previews", func(t *testing.T) {
		t.Run("text", func(t *testing.T) {
			t.Parallel()
			said = run(t, a.dir, a.env, args...)
		})
		t.Run("json", func(t *testing.T) {
			t.Parallel()
			plan = run(t, a.dir, a.env, append(slices.Clone(args), "--json")...)
		})
	})
	t.Logf("init ended %d\n%s%s", said.code, said.stdout, said.stderr)
	applied := run(t, a.dir, a.env, append(args, "--apply")...)
	ends(t, "init --apply", applied, 0, "done")
	ends(t, "fetch --apply", run(t, a.dir, a.env, "fetch", "--apply"), 0, "done")

	installed := outsidePrograms(t)
	// init prints no entry for golangci-lint: its install line is a go install, and this is the binary of task tools
	installed.tools["golangci-lint@2.15.0"] = resolved(t, realLinter(t, "golangci-lint"))
	all := wiringLines(t, plan.stdout)
	var lines []wiringLine
	var imports, exported string
	for _, l := range all {
		switch {
		case l.Kind == "install" && l.Place.How == "command" && strings.HasPrefix(l.Text, "pnpm ") && !strings.Contains(l.Text, outsideThe):
			// corepack runs the pnpm the project pins; the job has no pnpm of its own on the PATH
			a.shell(t, "corepack "+l.Text)
		case l.Place.How == "import":
			imports += l.Text + "\n"
		case l.Place.How == "exported":
			exported += "  " + l.Text + "\n"
		default:
			lines = append(lines, l)
		}
	}
	if imports != "" {
		own := read(t, a.dir, "eslint.config.mjs")
		put(t, a.dir, map[string]string{"eslint.config.mjs": imports + strings.Replace(own, "export default [\n", "export default [\n"+exported, 1)})
	}
	ci, _ := follow(t, a.dir, ".", a.host, installed, lines)
	installed.astGrep(t, a.dir, a.host, all)
	if len(ci) > 0 {
		put(t, a.dir, map[string]string{".github/workflows/ci.yml": "on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n" + strings.Join(ci, "")})
	}
	installed.name(t, a.env)
	if strings.Contains(flat(said.stdout), "type gragas upgrade") {
		// the words say added to git, and a commit is not asked for
		gitIn(t, a.dir, a.env, "add", "-A")
		// --apply prints no plan, and only the plan says why a tool is left out
		// of the record
		planned := run(t, a.dir, a.env, "upgrade")
		t.Logf("upgrade ended %d\n%s%s", planned.code, planned.stdout, planned.stderr)
		if strings.Contains(flat(planned.stdout), "Tools left out of the record of your weaker lines") {
			t.Error("upgrade after the printed steps leaves a tool out of the record")
		}
		ends(t, "upgrade --apply", run(t, a.dir, a.env, "upgrade", "--apply"), 0, "done")
	}
	commitAll(t, a.dir, a.env)
	return flat(applied.stdout + applied.stderr)
}

// moveOwn takes the steps init names for the project's own golangci-lint file,
// up to the preset: its lines go into gragas's file and the file goes.
func (a *adopter) moveOwn(t *testing.T, own string) {
	t.Helper()
	put(t, a.dir, map[string]string{ownGolangci: own})
	if err := confine.Remove(configtest.Root(t, a.dir), ".golangci.yml"); err != nil {
		t.Fatal(err)
	}
	ends(t, "preset with the moved lines", run(t, a.dir, a.env, "preset", "--apply"), 0, "done")
}

// shell runs a line that must end 0.
func (a *adopter) shell(t *testing.T, line string) {
	t.Helper()
	if out, err := pasted(t, a.dir, a.host, line); err != nil {
		t.Fatalf("%q: %v\n%s", line, err, out)
	}
}

// passes says of each line whether it ends 0.
func (a *adopter) passes(t *testing.T, lines []string) string {
	t.Helper()
	var got string
	for _, line := range lines {
		out, err := pasted(t, a.dir, a.host, line)
		t.Logf("%q: %v\n%s", line, err, out)
		got += line + ": " + strconv.FormatBool(err == nil) + "\n"
	}
	return got
}

// check is check in the project, which must end with code and say what says
// matches.
func (a *adopter) check(t *testing.T, what string, code int, says ...string) string {
	t.Helper()
	r := run(t, a.dir, a.env, "check")
	out := r.stdout + r.stderr
	t.Logf("%s: check ended %d\n%s", what, r.code, out)
	if r.code != code {
		t.Fatalf("%s: check ended %d, want %d\n%s", what, r.code, code, out)
	}
	for _, s := range says {
		if !regexp.MustCompile(s).MatchString(out) {
			t.Errorf("%s: check does not say %q\n%s", what, s, out)
		}
	}
	return out
}

// waived records a waiver for the rule, places the files again and asks for a
// check that ends 0.
func (a *adopter) waived(t *testing.T, rule string) {
	t.Helper()
	ends(t, "waive "+rule, run(t, a.dir, a.env, "waive", rule, "--path", ".", "--reason", "the team keeps its setting",
		"--waiver-owner", "team-a", "--expiry", "2099-12-31", "--apply"), 0, "done")
	ends(t, "preset with the waiver", run(t, a.dir, a.env, "preset", "--apply"), 0, "done")
	commitAll(t, a.dir, a.env)
	a.check(t, "with the waiver of "+rule, 0)
}

// reportAll sets every rule at report in the pin and places the files again.
func (a *adopter) reportAll(t *testing.T) {
	t.Helper()
	pin := read(t, a.dir, ".gragas/pin.json")
	put(t, a.dir, map[string]string{".gragas/pin.json": strings.Replace(pin, "{", `{"level":[{"for":"all","is":"report","reason":"A gentle start."}],`, 1)})
	ends(t, "preset at report", run(t, a.dir, a.env, "preset", "--apply"), 0, "done")
	commitAll(t, a.dir, a.env)
}

var shownLine = regexp.MustCompile(`^  ([a-z-]+): (\S.*)$`)

// runShown pastes each line check prints for the rules it only reports, and
// asks that it names the file that breaks them. It gives the lines' tools.
func (a *adopter) runShown(t *testing.T, out, file string) (tools []string) {
	t.Helper()
	_, block, ok := strings.Cut(out, "Run with the rules only reported\n")
	if !ok {
		t.Fatalf("check prints no line for the rules it only reports\n%s", out)
	}
	for line := range strings.SplitSeq(block, "\n") {
		m := shownLine.FindStringSubmatch(line)
		if m == nil {
			break
		}
		said, err := pasted(t, a.dir, a.host, m[2])
		t.Logf("%q: %v\n%s", m[2], err, said)
		if !strings.Contains(said, file) {
			t.Errorf("%q does not name %s: %v\n%s", m[2], file, err, said)
		}
		tools = append(tools, m[1])
	}
	return tools
}

// ownESLintFile is a team's own ESLint file of more than 400 lines, with one
// line weaker than a should rule.
func ownESLintFile() string {
	var b strings.Builder
	b.WriteString("// This project's own ESLint file.\nimport tseslint from \"typescript-eslint\";\n\nexport default [\n" +
		"  { files: [\"**/*.ts\"], languageOptions: { parser: tseslint.parser }, plugins: { \"@typescript-eslint\": tseslint.plugin } },\n")
	rules := []string{"no-dupe-keys", "no-dupe-args", "no-func-assign", "no-unreachable", "no-unsafe-finally", "use-isnan", "valid-typeof", "no-caller"}
	for group := range 32 {
		b.WriteString("  // group " + strconv.Itoa(group+1) + " of the team's own rules\n  {\n    files: [\"**/*.ts\"],\n    rules: {\n")
		for _, r := range rules {
			b.WriteString("      \"" + r + "\": \"error\",\n")
		}
		b.WriteString("    },\n  },\n")
	}
	b.WriteString("  { files: [\"**/*.ts\"], rules: { \"no-empty\": \"error\", \"@typescript-eslint/no-explicit-any\": \"warn\" } },\n];\n")
	return b.String()
}

// TestRealPluginsATypeScriptProjectKeepsItsOwnSettings: a TypeScript project
// with a long ESLint file of its own follows the release. Its build is as
// before.
// Risk: init's steps change what the project's own build says.
func TestRealPluginsATypeScriptProjectKeepsItsOwnSettings(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	a := typeScriptProject(t, plugins)
	build := []string{"node_modules/.bin/eslint .", "node_modules/.bin/tsc --noEmit"}
	before := a.passes(t, build)

	a.adopt(t, "ts")
	if after := a.passes(t, build); after != before {
		t.Errorf("the build before gragas:\n%safter init's steps:\n%s", before, after)
	}
	a.check(t, "after init's steps", 0)
}

// TestRealPluginsATypeScriptProjectNamesAWeakerTscLine: in such a project a tsc
// setting made weaker later is named until a waiver records it.
// Risk: the real plugin reads the project's own tsc file otherwise than a
// stand-in, so a weaker line goes unnamed or a recorded one fails.
func TestRealPluginsATypeScriptProjectNamesAWeakerTscLine(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	a := typeScriptProject(t, plugins)
	a.adopt(t, "ts")
	a.check(t, "after init's steps", 0)

	// one new line weaker than a should rule of tsc; the line recorded before does not fail
	put(t, a.dir, map[string]string{"tsconfig.json": strings.Replace(read(t, a.dir, "tsconfig.json"), `"noEmit":true`, `"noEmit":true,`+"\n"+`"noImplicitReturns":false`, 1)})
	out := a.check(t, "noImplicitReturns off", 1, `tsconfig\.json:\d+`, `ts[.]errors[.]7`)
	// a recorded line stays listed, so that it does not fail is read where the failing rows are
	_, after, found := strings.Cut(out, "Findings that end the check")
	ends, _, _ := strings.Cut(after, "Listed only")
	if !found || strings.Contains(ends, "no-explicit-any") || strings.Contains(ends, "ts.errors.5") {
		t.Errorf("the line recorded at init fails, or no row ends the check\n%s", out)
	}
	a.waived(t, "ts.errors.7")
}

// TestRealPluginsATypeScriptProjectKeepsItsOwnLinters: in such a project an
// ESLint rule that only warns is named until a waiver records it.
// Risk: the real plugin reads the project's own ESLint file otherwise than a
// stand-in, so a weaker line goes unnamed or a recorded one fails.
func TestRealPluginsATypeScriptProjectKeepsItsOwnLinters(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	a := typeScriptProject(t, plugins)
	a.adopt(t, "ts")
	a.check(t, "after init's steps", 0)

	eslint := read(t, a.dir, "eslint.config.mjs")
	put(t, a.dir, map[string]string{"eslint.config.mjs": strings.Replace(eslint, "\n];\n", "\n  { files: [\"**/*.ts\"], rules: { \"no-empty\": \"warn\" } },\n];\n", 1)})
	a.check(t, "no-empty only warns", 1, `eslint[.]config[.]mjs`, `ts[.]errors[.]8`)
	a.waived(t, "ts.errors.8")
}

// TestRealPluginsATypeScriptProjectNamesAnAstGrepRuleOff: in such a project an
// ast-grep rule switched off on the CI line is named until a waiver records it.
// Risk: the real plugin reads the project's own CI line otherwise than a
// stand-in, so a weaker line goes unnamed or a recorded one fails.
func TestRealPluginsATypeScriptProjectNamesAnAstGrepRuleOff(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	a := typeScriptProject(t, plugins)
	a.adopt(t, "ts")
	a.check(t, "after init's steps", 0)

	workflow := read(t, a.dir, ".github/workflows/ci.yml")
	off := strings.Replace(workflow, "ast-grep scan\n", "ast-grep scan --off=no-console\n", 1)
	if off == workflow {
		t.Fatalf("no ast-grep step to switch a rule off in\n%s", workflow)
	}
	put(t, a.dir, map[string]string{".github/workflows/ci.yml": off})
	a.check(t, "no-console off on the CI line", 1, `ts[.]errors[.]3`)
	a.waived(t, "ts.errors.3")
}

// TestRealPluginsATypeScriptProjectAtReportRunsAsBefore: such a project with
// every rule at report. Its ESLint and tsc runs are as before gragas.
// Risk: a real plugin reads a project's own file otherwise than a stand-in, so
// a project cannot start gently.
func TestRealPluginsATypeScriptProjectAtReportRunsAsBefore(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	a := typeScriptProject(t, plugins)

	// what breaks the release's rules and passes the project's own ESLint run, asked before gragas is there
	const breaks = "export var n = 1;\nconsole.log(n);\nexport function f(x: any) {\n  if (x) {\n    return 1;\n  }\n}\n"
	const strict = "node_modules/.bin/eslint --max-warnings 0 src/a.ts src/v.ts"
	put(t, a.dir, map[string]string{"src/v.ts": strings.Replace(breaks, "x: any", "x: number", 1)})
	beforeBroken := a.passes(t, []string{strict})
	// the same file passes the project's own tsc run, which must still pass it at report
	tsc := []string{"node_modules/.bin/tsc --noEmit"}
	beforeClean := a.passes(t, tsc)
	if !strings.Contains(beforeClean, ": true\n") {
		t.Fatalf("tsc fails before gragas: %s", beforeClean)
	}
	if err := confine.Remove(configtest.Root(t, a.dir), "src/v.ts"); err != nil {
		t.Fatal(err)
	}

	// a file that only tsc's strict setting, which TypeScript 6 has by default, refuses
	loose := map[string]string{"src/s.ts": "export const w = (s?: string) => s.length;\n"}
	put(t, a.dir, loose)
	beforeTsc := a.passes(t, tsc)
	if !strings.Contains(beforeTsc, ": false\n") {
		t.Fatalf("tsc passes before gragas, so a setting turned off would not show: %s", beforeTsc)
	}
	if err := confine.Remove(configtest.Root(t, a.dir), "src/s.ts"); err != nil {
		t.Fatal(err)
	}

	a.adopt(t, "ts")
	a.reportAll(t)
	put(t, a.dir, loose)
	if after := a.passes(t, tsc); after != beforeTsc {
		t.Errorf("tsc at report:\n%sbefore gragas:\n%s", after, beforeTsc)
	}
	if err := confine.Remove(configtest.Root(t, a.dir), "src/s.ts"); err != nil {
		t.Fatal(err)
	}
	put(t, a.dir, map[string]string{"src/v.ts": strings.Replace(breaks, "x: any", "x: number", 1)})
	if after := a.passes(t, []string{strict}); after != beforeBroken {
		t.Errorf("at report:\n%sbefore gragas:\n%s", after, beforeBroken)
	}
	if after := a.passes(t, tsc); after != beforeClean {
		t.Errorf("tsc at report:\n%sbefore gragas:\n%s", after, beforeClean)
	}
	// ast-grep had no step before gragas, so its step at report passes
	if got := a.passes(t, []string{"node_modules/.bin/ast-grep scan"}); !strings.Contains(got, ": true\n") {
		t.Errorf("ast-grep's step at report fails: %s", got)
	}
	out := a.check(t, "at report", 0)
	if tools := a.runShown(t, out, "v.ts"); strings.Join(tools, " ") != "ast-grep eslint tsc" {
		t.Errorf("check prints lines of %q, want ast-grep, eslint and tsc", tools)
	}
}

// goProject is a Go program with a golangci-lint file of its own.
func goProject(t *testing.T, plugins, own, program string) *adopter {
	t.Helper()
	a := newAdopter(t, plugins, "go", map[string]string{"go.mod": "module example.test/program\n\ngo 1.24\n", "main.go": program, ".golangci.yml": own})
	// golangci-lint ends a run while another holds the lock in its temporary folder
	temp, err := proc.TempEnv(testenv.TempDir(t))
	if err != nil {
		t.Fatal(err)
	}
	a.host = append(a.host, temp...)
	return a
}

// typeScriptProject is a TypeScript project with a long ESLint file of its own, its packages installed.
func typeScriptProject(t *testing.T, plugins string) *adopter {
	t.Helper()
	const tsconfig = `{"compilerOptions":{"noEmit":true},"include":["src"]}` + "\n"
	own := ownESLintFile()
	if n := strings.Count(own, "\n"); n < 400 {
		t.Fatalf("the ESLint file has %d lines, want 400", n)
	}
	a := newAdopter(t, plugins, "ts", map[string]string{
		"package.json": `{"name":"program","private":true,"type":"module","packageManager":"` + pnpmPinned + `",` +
			`"devDependencies":{"eslint":"10.16.0","typescript":"6.0.3","typescript-eslint":"8.74.0"}}` + "\n",
		// pnpm ends an add with an error over a package whose install script the project has not decided on
		"pnpm-workspace.yaml": "strictDepBuilds: false\n",
		"tsconfig.json":       tsconfig,
		"eslint.config.mjs":   own,
		"src/a.ts":            "export const a = 1;\n",
		".gitignore":          "node_modules/\n",
	})
	a.shell(t, "corepack pnpm install")
	return a
}

const goProgram = "// Package main is the program.\npackage main\n\nfunc main() {}\n"

// goBreaks leaves an error unchecked and a function unused.
const goBreaks = "package main\n\nimport \"os\"\n\nfunc gone() { os.Remove(\"gone\") }\n"

// TestRealPluginsAGoProjectSwitchesARuleOffInItsOwnFile: a should rule switched
// off in the project's own golangci-lint file is named with its line, until a
// waiver records it.
// Risk: the real plugin names no line, or the waiver does not reach the file it
// builds.
func TestRealPluginsAGoProjectSwitchesARuleOffInItsOwnFile(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	a := newAdopter(t, plugins, "go", map[string]string{"go.mod": "module example.test/program\n\ngo 1.24\n", "main.go": goProgram})
	a.adopt(t, "go")
	a.check(t, "after init's steps", 0)

	put(t, a.dir, map[string]string{".gragas/presets/golangci-lint/project.yml": "version: \"2\"\nlinters:\n  disable: [unused]\n"})
	ends(t, "preset with the project's line", run(t, a.dir, a.env, "preset", "--apply"), 0, "done")
	a.check(t, "unused off", 1, `golangci-lint/project\.yml:3`, `go[.]errors[.]6`)
	a.waived(t, "go.errors.6")
}

// TestRealPluginsAGoProjectAtReportBuildsAsBefore: a Go program with a
// golangci-lint file of its own moves its lines as init says and sets every
// rule at report: its lint passes as before gragas, and the printed line for
// the rules only reported names what breaks them.
// Risk: a rule at report still fails the project's own run.
func TestRealPluginsAGoProjectAtReportBuildsAsBefore(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	const own = "version: \"2\"\nlinters:\n  default: none\n  enable: [govet]\n"
	a := newAdopter(t, plugins, "go", map[string]string{
		"go.mod": "module example.test/program\n\ngo 1.24\n", "main.go": goProgram, "broken.go": goBreaks, ".golangci.yml": own,
	})
	before := a.passes(t, []string{"golangci-lint run"})

	a.adopt(t, "go")
	a.moveOwn(t, own)
	ends(t, "upgrade --apply", run(t, a.dir, a.env, "upgrade", "--apply"), 0, "done")
	a.reportAll(t)

	const placed = "golangci-lint run --config .gragas/presets/golangci-lint/.golangci.yml"
	if after := strings.Replace(a.passes(t, []string{placed}), placed, "golangci-lint run", 1); after != before {
		t.Errorf("at report:\n%sbefore gragas:\n%s", after, before)
	}
	out := a.check(t, "at report", 0)
	if tools := a.runShown(t, out, "broken.go"); strings.Join(tools, " ") != "golangci-lint" {
		t.Errorf("check prints lines of %q, want golangci-lint", tools)
	}
}

const ownGolangci = ".gragas/presets/golangci-lint/project.yml"

// TestRealPluginsAGoProjectKeepsItsOwnSettings: a Go program with a
// golangci-lint file of its own follows the release by the printed steps. Its
// lint passes as before and check ends 0, with the weaker line of its file
// recorded, of a rule or of none. The recorded line fails once its value
// changes, a new weaker line is named with its line and upgrade does not record
// it, and a line added to the record by hand is named.
// Risk: a project that did every step fails for good, or its record clears
// more than the lines it had.
func TestRealPluginsAGoProjectKeepsItsOwnSettings(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	// the lines added below each own file
	const added = "  exclusions:\n    paths:\n      - main.go\n"
	for name, c := range map[string]struct {
		own, program, at, changed string
	}{
		"a default of none": {
			own: "version: \"2\"\nlinters:\n  default: none\n  enable: [govet]\n", program: goProgram,
			at: `golangci-lint/project\.yml:7`, changed: "default: fast",
		},
		"a linter of a should rule off": {
			own: "version: \"2\"\nlinters:\n  disable: [unused]\n", program: goProgram + "\nfunc gone() {}\n",
			at: `golangci-lint/project\.yml:6`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := goProject(t, plugins, c.own, c.program)
			before := a.passes(t, []string{"golangci-lint run"})

			said := a.adopt(t, "go")
			if !strings.Contains(said, "and then gragas upgrade --apply") {
				t.Fatalf("init's step for the file does not end on the upgrade: %s", said)
			}
			a.moveOwn(t, c.own)
			ends(t, "upgrade --apply", run(t, a.dir, a.env, "upgrade", "--apply"), 0, "done")
			commitAll(t, a.dir, a.env)
			const placed = "golangci-lint run --config .gragas/presets/golangci-lint/.golangci.yml"
			if after := strings.Replace(a.passes(t, []string{placed}), placed, "golangci-lint run", 1); after != before {
				t.Errorf("the build before gragas:\n%safter the printed steps:\n%s", before, after)
			}
			a.check(t, "after the printed steps", 0)
			record := read(t, a.dir, ".gragas/baseline.jsonl")

			if c.changed != "" {
				put(t, a.dir, map[string]string{ownGolangci: strings.Replace(c.own, "default: none", c.changed, 1)})
				ends(t, "preset with another value", run(t, a.dir, a.env, "preset", "--apply"), 0, "done")
				a.check(t, "the recorded line's value changed", 1, `golangci-lint/project\.yml:3`)
			}

			// a file of the tool's own written anew, and moved: the tool is named already
			put(t, a.dir, map[string]string{".golangci.yml": c.own + added})
			a.moveOwn(t, c.own+added)
			again := run(t, a.dir, a.env, "upgrade", "--apply")
			t.Logf("upgrade ended %d\n%s%s", again.code, again.stdout, again.stderr)
			if got := read(t, a.dir, ".gragas/baseline.jsonl"); got != record {
				t.Errorf("upgrade wrote the record anew:\n%swas\n%s", got, record)
			}
			a.check(t, "a new weaker line", 1, c.at)

			put(t, a.dir, map[string]string{ownGolangci: c.own})
			ends(t, "preset as recorded", run(t, a.dir, a.env, "preset", "--apply"), 0, "done")
			commitAll(t, a.dir, a.env)
			a.env["GRAGAS_BASE_REF"] = "main"
			byHand := `{"file":"` + ownGolangci + `","folder":"","format":1,"kind":"weaker","rule":"","text":"added by hand","theirs":"\"x\"","tool":"golangci-lint"}` + "\n"
			first := regexp.MustCompile(`(?m)^\{("everywhere":true,)?"file":`).FindStringIndex(record)
			if first == nil {
				t.Fatalf("the record holds no line: %s", record)
			}
			put(t, a.dir, map[string]string{".gragas/baseline.jsonl": record[:first[0]] + byHand + record[first[0]:]})
			a.check(t, "a line of no rule added by hand", 1, `that\s+it\s+had\s+not\s+at\s+the\s+merge\s+base`)
		})
	}
}
