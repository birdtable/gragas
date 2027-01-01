package journeys

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"
	testenv "github.com/birdtable/go-testkit"
)

// The projects of a repository's folder (placed_scenes_test.go) with the real plugins and linters: each is set up
// with init, the lines init prints are followed, check ends as the scene says, and then each break is planted.

// placedBook is a small book that binds one must rule to each of four linters.
func placedBook() map[string]string {
	rule := func(n, files, tool, entry, value, options string) string {
		return `{"id":"go.errors.` + n + `","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",` +
			`"files":["` + files + `"],"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
			`"bindings":[{"tool":"` + tool + `","target":"source","entry":"` + entry + `"` + value + `,"severity":"error","rung":0,"run_point":"push"` + options + `}]}` + "\n"
	}
	tool := func(name string) string {
		return `{"description":"` + name + `","hand_written_presets":false,"parts":[],"tool_id":"` + name + `"}` + "\n"
	}
	return map[string]string{
		"rulebook.json": `{"contract":3,"name":"example","version":"1.0.0","kind":"base","language":"en","min_engine":"0.13.0",` +
			`"licence_rules":"CC-BY-4.0","licence_presets":"CC-BY-4.0","contribution":"open","decision_required":false,"trial_releases":1,` +
			`"review_days":30,"statement_words":0,"reasoning_words":0,"checker_second_reviewer":true,"checker_proof":"sandboxed",` +
			`"presets_in_tree":false,"rule_file_dimensions":["layer","part","concern"],"owners":[{"checker_publishers":false,"owner_id":"team-a"}],` +
			`"layers":[{"key":"lang","name":"Language","parts":[{"key":"go","name":"Go","concerns":[{"key":"errors","name":"Errors"}]}]}]}` + "\n",
		"dimensions.jsonl": `{"description":"Layer","dimension_id":"layer","when_missing":"nothing"}
{"description":"Part","dimension_id":"part","when_missing":"nothing"}
{"description":"Concern","dimension_id":"concern","when_missing":"nothing"}
`,
		"tag_relations.jsonl": `{"related_tag_id":"lang","relation":"implies","tag_id":"go"}
{"related_tag_id":"go","relation":"implies","tag_id":"go.errors"}
`,
		"tags.jsonl": `{"description":"Language","dimension_id":"layer","position":1,"tag_id":"lang"}
{"description":"Go","dimension_id":"part","position":1,"tag_id":"go"}
{"description":"Errors","dimension_id":"concern","position":1,"tag_id":"go.errors"}
`,
		"sources.jsonl": `{"kind":"guide","locator":"url:https://go.dev/doc/effective_go","source_id":"effective-go","title":"Effective Go","verified":"2026-11-01"}` + "\n",
		"tools.jsonl":   tool("ast-grep") + tool("golangci-lint") + tool("markdownlint-cli2") + tool("tsc"),
		// the one preset input a manifest of the four names; {} is no settings, as what a binding says is not set there
		"presets/golangci-lint/settings.yml": "{}\n",
		"lang/go/rules/errors.jsonl": rule("1", "**/*.go", "golangci-lint", "errcheck", "", "") +
			rule("2", "**/*.ts", "tsc", "strict", `,"value":true`, "") +
			rule("3", "**/*.ts", "ast-grep", "no-console", `,"value":{"pattern":"console.log($A)"}`, `,"options":{"language":"typescript","message":"console.log is left in"}`) +
			rule("4", "**/*.md", "markdownlint-cli2", "MD040", "", ""),
	}
}

// placedRelease approves the four plugins of placedBook in source, builds its presets and releases it. It runs no
// linter and no printed line.
func placedRelease(t *testing.T, source builtSource, plugins string) builtRelease {
	t.Helper()
	for _, name := range []string{"ast-grep", "golangci-lint", "markdownlint-cli2", "tsc"} {
		realApproved(t, source, plugins, name)
	}
	ends(t, "preset in the book", run(t, source.book, source.env, "preset", "--apply"), 0, "done")
	return source.release(t, "")
}

// TestRealPluginsInAFolderBookReleases: the small book of the folder projects takes the four real plugins and is
// released.
// Risk: the book lacks something a real plugin asks of it, and no project of any case is ever set up.
func TestRealPluginsInAFolderBookReleases(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	env := ruleEnv(t)
	shortFolders(t, env)
	placedRelease(t, builtSourceOf(t, env, placedBook()), plugins)
}

// TestRealPluginsInAFolderSayWhatTheyPrint: every other scene's projects, from the first, set up from their own folders
// with a release of the small book. The scenes are in two tests, so that one CI job runs half of them.
// Risk: a project in a folder is refused, its lines lead elsewhere, or a tool counts a path wrong.
func TestRealPluginsInAFolderSayWhatTheyPrint(t *testing.T) {
	t.Parallel()
	inFolders(t, 0)
}

// TestRealPluginsInMoreFoldersSayWhatTheyPrint: the scenes TestRealPluginsInAFolderSayWhatTheyPrint leaves.
// Risk: the same, over those scenes.
func TestRealPluginsInMoreFoldersSayWhatTheyPrint(t *testing.T) {
	t.Parallel()
	inFolders(t, 1)
}

// inFolders runs every other scene, from the one at first.
func inFolders(t *testing.T, first int) {
	t.Helper()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	env := ruleEnv(t)
	shortFolders(t, env)
	source := builtSourceOf(t, env, placedBook())
	built := placedRelease(t, source, plugins)
	linter := realLinter(t, "golangci-lint")
	golangci := filepath.Dir(linter)
	// a printed line and an install script see nothing else of the job, so not the files its later steps read
	host := []string{"PATH=" + golangci + string(os.PathListSeparator) + os.Getenv("PATH"), homeKey + "=" + testenv.TempDir(t), "GOTOOLCHAIN=local"}

	all := scenes()
	for i := first; i < len(all); i += 2 {
		s := all[i]
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			env := ownSettings(t, env)
			dir := newFolder(t)
			put(t, dir, s.files)
			// the printed installs write node_modules, which no project commits
			put(t, dir, map[string]string{".gitignore": "node_modules/\n"})
			gitIn(t, dir, env, "init", "-q", "-b", "main")
			gittest.SetConfig(t, dir, "gc.auto", "0")
			gittest.SetConfig(t, dir, "maintenance.auto", "false")
			commitAll(t, dir, env)
			var ci []string
			lines := map[string][]wiringLine{}
			installed := outsidePrograms(t)
			// init prints no entry for golangci-lint: its install line is a go install, and this is the binary of task tools
			installed.tools["golangci-lint@2.15.0"] = resolved(t, linter)
			noModule, plans := map[string]bool{}, map[string]string{}
			for _, p := range s.projects {
				at := filepath.Join(dir, p)
				args := []string{"init", "--kind", "project", "--rulebook", built.name, "--from", source.bare,
					"--version", built.version, "--tags", "part:go"}
				plan := run(t, at, env, append(args, "--json")...)
				t.Logf("%s: init --json ended %d\n%s%s", p, plan.code, plan.stdout, plan.stderr)
				ends(t, "init --apply in "+p, run(t, at, env, append(args, "--apply")...), 0, "done")
				ends(t, "fetch --apply in "+p, run(t, at, env, "fetch", "--apply"), 0, "done")
				lines[p], plans[p] = wiringLines(t, plan.stdout), plan.stdout
				steps, without := follow(t, dir, p, host, installed, followed(t, p, s.unfollowed, lines[p]))
				ci, noModule[p] = append(ci, steps...), without
				installed.astGrep(t, filepath.Join(dir, p), host, lines[p])
			}
			for _, line := range s.steps {
				ci = append(ci, "      - run: |\n          "+line+"\n")
			}
			if len(ci) > 0 {
				put(t, dir, map[string]string{".github/workflows/ci.yml": "on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n" + strings.Join(ci, "")})
			}
			commitAll(t, dir, env)
			installed.name(t, env)
			if s.asked != nil {
				s.asked(t, dir, env)
				commitAll(t, dir, env)
			}
			before := map[string]string{}
			goFiles := slices.ContainsFunc(slices.Collect(maps.Keys(s.files)), func(f string) bool { return strings.HasSuffix(f, ".go") })
			for _, p := range s.projects {
				r := run(t, filepath.Join(dir, p), env, "check")
				t.Logf("%s: check ended %d\n%s%s", p, r.code, r.stdout, r.stderr)
				before[p] = flat(r.stdout + r.stderr)
				if want := s.finds[p]; want != "" {
					oneWeakerLine(t, p, run(t, filepath.Join(dir, p), env, "check", "--json"), want)
				} else if r.code != s.ends {
					t.Errorf("%s: check after the printed lines ended %d, want %d", p, r.code, s.ends)
				}
				for _, says := range s.says {
					if !strings.Contains(before[p], says) {
						t.Errorf("%s: check does not say %q", p, says)
					}
				}
				if noModule[p] {
					// check says nothing of golangci-lint where the repository
					// holds no Go file, and init's document says why
					said := before[p]
					if !goFiles {
						said = plans[p]
					}
					if !strings.Contains(said, "no go.mod lies in this folder or above it") {
						t.Errorf("%s: no run line of golangci-lint, and nothing says why", p)
					}
				}
				for _, b := range s.unheld {
					if b.at == p && !strings.Contains(flat(r.stdout+r.stderr), b.says) {
						t.Errorf("%s: check does not say %q", p, b.says)
					}
				}
			}
			if s.below != nil {
				s.below(t, dir, env)
			}
			for _, b := range slices.Concat(s.found, s.logged, s.silent) {
				put(t, filepath.Join(dir, b.at), map[string]string{b.file: b.text})
			}
			for _, b := range s.found {
				out := toolOutput(t, filepath.Join(dir, b.at), host, b.tool, lines[b.at])
				if !names(out, b) {
					t.Errorf("%s in %s does not find %s by its path:\n%s", b.tool, b.at, b.file, out)
				}
			}
			for _, b := range s.logged {
				toolOutput(t, filepath.Join(dir, b.at), host, b.tool, lines[b.at])
			}
			for _, b := range s.silent {
				out := toolOutput(t, filepath.Join(dir, b.at), host, b.tool, lines[b.at])
				if strings.Contains(out, strings.TrimPrefix(b.file, "../")) {
					t.Errorf("%s in %s names %s, which it must leave out:\n%s", b.tool, b.at, b.file, out)
				}
			}
			for _, b := range s.weaker {
				was := read(t, filepath.Join(dir, b.at), b.file)
				put(t, filepath.Join(dir, b.at), map[string]string{b.file: b.text})
				r := run(t, filepath.Join(dir, b.at), env, "check")
				end, named := 1, strings.Contains(r.stdout+r.stderr, b.file)
				if s.ends == 4 {
					end, named = 4, strings.Contains(flat(r.stdout+r.stderr), b.says) && !strings.Contains(before[b.at], b.says)
				}
				if r.code != end || !named {
					t.Errorf("check over a weaker %s ended %d, want %d with a finding of it\n%s%s", b.file, r.code, end, r.stdout, r.stderr)
				}
				put(t, filepath.Join(dir, b.at), map[string]string{b.file: was})
			}
		})
	}
}

// oneWeakerLine holds r, check --json in the project p, to end 1 on one finding: a weaker line, said from want.
func oneWeakerLine(t *testing.T, p string, r result, want string) {
	t.Helper()
	var doc struct{ Findings []struct{ Msg string } }
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("%s: check --json gave no JSON document: %v\n%s%s", p, err, r.stdout, r.stderr)
	}
	if r.code != 1 || len(doc.Findings) != 1 || !strings.HasPrefix(doc.Findings[0].Msg, want) || !strings.Contains(doc.Findings[0].Msg, " is weaker than ") {
		t.Errorf("%s: check ended %d, want 1 on one weaker line from %q\n%s", p, r.code, want, r.stdout)
	}
}

// ownSettings is env with a copy of its settings file in a folder of t's own: the scenes run at once,
// and each writes its tools file and its PATH into these.
func ownSettings(t *testing.T, env map[string]string) map[string]string {
	t.Helper()
	was := env["GRAGAS_CONFIG"]
	own := maps.Clone(env)
	own["GRAGAS_CONFIG"] = filepath.Join(filestest.Private(t), "settings.json")
	filestest.WriteFile(t, own["GRAGAS_CONFIG"], []byte(read(t, filepath.Dir(was), filepath.Base(was))))
	return own
}

// wiringLine is one printed line, as the binary's document holds it.
type wiringLine struct {
	Kind     string `json:"kind"`
	Tool     string `json:"tool"`
	Text     string `json:"text"`
	Optional bool   `json:"optional"`
	Place    struct {
		How     string `json:"how"`
		File    string `json:"file"`
		At      string `json:"at"`
		Unknown string `json:"unknown"`
	} `json:"place"`
}

// wiringLines are the lines of init's JSON document, wherever in it they stand.
func wiringLines(t *testing.T, doc string) []wiringLine {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatalf("init --json gave no JSON document: %v\n%s", err, doc)
	}
	var out []wiringLine
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if _, ok := v["place"]; ok && v["kind"] != nil && v["text"] != nil {
				data, err := json.Marshal(v)
				if err != nil {
					t.Fatal(err)
				}
				var l wiringLine
				if err := json.Unmarshal(data, &l); err != nil {
					t.Fatal(err)
				}
				out = append(out, l)
				return
			}
			for _, k := range slices.Sorted(maps.Keys(v)) {
				walk(v[k])
			}
		case []any:
			for _, below := range v {
				walk(below)
			}
		}
	}
	walk(v)
	if len(out) == 0 {
		t.Fatalf("init --json holds no wiring line\n%s", doc)
	}
	return out
}

// outsideThe is what init's lines say for a folder outside the project, which the person picks.
const outsideThe = "<folder-outside-the-project>"

// programs are what a case installs outside its projects, and the entries of its tools file that name them.
type programs struct {
	folder string
	tools  map[string]string
}

func outsidePrograms(t *testing.T) *programs {
	t.Helper()
	return &programs{folder: resolved(t, testenv.TempDir(t)), tools: map[string]string{}}
}

func resolved(t *testing.T, name string) string {
	t.Helper()
	got, err := confine.Resolve(name)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// astGrep installs the ast-grep that init installs into the project at dir once more, outside it, and names it. init
// prints no line and no entry for that, and check starts no program below the project: whether init should is asked
// apart from this walk.
func (o *programs) astGrep(t *testing.T, dir string, host []string, lines []wiringLine) {
	t.Helper()
	for _, l := range lines {
		_, version, ok := strings.Cut(l.Text, "@ast-grep/cli@")
		if !ok || l.Kind != "install" {
			continue
		}
		version, _, _ = strings.Cut(version, " ")
		into := filepath.Join(o.folder, "ast-grep")
		line := "npm install --prefix " + into + " @ast-grep/cli@" + version
		if out, err := pasted(t, dir, host, line); err != nil {
			t.Errorf("%q: %v\n%s", line, err, out)
		}
		o.tools["ast-grep@"+version] = filepath.Join(into, "node_modules", ".bin", "ast-grep")
	}
}

// name writes the tools file of env's own and shuts the network for what check reads a config with, without which
// check makes no scratch folder for a tool. env finds the node that task tools placed, which runs the tools of npm.
func (o *programs) name(t *testing.T, env map[string]string) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"version": 1, "tools": o.tools})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(resolved(t, testenv.TempDir(t)), "tools.json")
	filestest.WriteFile(t, file, data)
	addSettings(t, env["GRAGAS_CONFIG"], map[string]any{"sandbox": "netblock", "tools": file})
	env["PATH"] = filepath.Join(moduleRoot(), ".tools", "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
}

// followed is lines without the line of tsc for each of unfollowed, each of
// which lines must hold.
func followed(t *testing.T, p string, unfollowed []string, lines []wiringLine) []wiringLine {
	t.Helper()
	out := slices.Clone(lines)
	for _, file := range unfollowed {
		was := len(out)
		out = slices.DeleteFunc(out, func(l wiringLine) bool { return l.Tool == "tsc" && l.Place.File == file })
		if len(out) == was {
			t.Errorf("%s: init printed no line of tsc for %s", p, file)
			continue
		}
		t.Logf("%s: left out: the line of tsc for %s", p, file)
	}
	return out
}

// follow does what each line init printed in the project p of the repository at dir says, and gives the CI steps.
// noModule says that p has no go.mod and holds a setting of golangci-lint, whose run line init then does not print.
// A line it has no way to follow fails the case. The golangci-lint of task tools stands in for its go install line.
func follow(t *testing.T, dir, p string, host []string, out *programs, lines []wiringLine) (ci []string, noModule bool) {
	t.Helper()
	at := filepath.Join(dir, p)
	for _, l := range lines {
		switch {
		case l.Optional || l.Kind == "run" || l.Kind == "pointer" || l.Kind == "env":
			t.Logf("%s: not followed: %s %s: %s", p, l.Kind, l.Tool, l.Text)
		// words of the command line that runs the tool: the run and CI lines hold them
		case l.Place.How == "words":
			noModule = followWords(t, dir, p, l, lines) || noModule
		case l.Kind == "ci":
			// a step at the root names no folder: check counts no step that has a working-directory for the root
			step := "      - run: |\n"
			if p != "." {
				step = "      - working-directory: " + p + "\n        run: |\n"
			}
			ci = append(ci, step+"          "+l.Text+"\n")
		case l.Kind == "install" && l.Place.How == "entry" && strings.Contains(l.Text, outsideThe):
			tool, program, ok := strings.Cut(strings.ReplaceAll(l.Text, outsideThe, out.folder), ": ")
			if !ok {
				t.Errorf("%s: no entry of a tools file in %q", p, l.Text)
			}
			out.tools[tool] = program
		case l.Kind == "install" && (l.Place.How == "entry" || strings.HasPrefix(l.Text, "go install ")):
			t.Logf("%s: not followed: %s", p, l.Text)
		case l.Place.How == "command":
			line := strings.ReplaceAll(l.Text, outsideThe, out.folder)
			if said, err := pasted(t, at, host, line); err != nil {
				t.Errorf("%s: %q: %v\n%s", p, line, err, said)
			}
		case l.Place.File == "":
			t.Errorf("%s: the line %q names no file: %s", p, l.Text, l.Place.Unknown)
		case l.Place.How == "line" || l.Place.How == "head" || l.Place.How == "first":
			was := placedText(t, at, l.Place.File)
			if l.Place.How == "line" {
				was += l.Text + "\n"
			} else {
				was = l.Text + "\n" + was
			}
			put(t, at, map[string]string{l.Place.File: was})
		case l.Place.How == "value" || l.Place.How == "entry":
			put(t, at, map[string]string{l.Place.File: placedValue(t, placedText(t, at, l.Place.File), l)})
		default:
			t.Errorf("%s: no way to follow %q, which goes in as %s", p, l.Text, l.Place.How)
		}
	}
	return ci, noModule
}

// followWords holds a setting of golangci-lint that is words of its command line to a run or CI line that holds
// them, and says whether init printed none because p has no go.mod.
func followWords(t *testing.T, dir, p string, l wiringLine, lines []wiringLine) (noModule bool) {
	t.Helper()
	if l.Kind == "setting" && l.Tool == "golangci-lint" && !goModule(dir, p) {
		noModule = true
	} else if l.Kind == "setting" && l.Tool == "golangci-lint" && !slices.ContainsFunc(lines, func(o wiringLine) bool {
		return o.Tool == l.Tool && (o.Kind == "run" || o.Kind == "ci") && strings.Contains(o.Text, l.Text)
	}) {
		t.Errorf("%s: no run or CI line of %s holds the words %q", p, l.Tool, l.Text)
	}
	t.Logf("%s: not followed: %s %s: %s", p, l.Kind, l.Tool, l.Text)
	return noModule
}

// goModule says whether a go.mod lies in the folder p of the repository at dir or above it.
func goModule(dir, p string) bool {
	for f := p; ; f = path.Dir(f) {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f), "go.mod")); err == nil {
			return true
		}
		if f == "." {
			return false
		}
	}
}

// placedText is the text of the file at name below dir, "" where there is none.
func placedText(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return string(data)
}

// placedValue is was with l's text at l's place: a JSON document at any depth, a YAML one at a key of its top.
func placedValue(t *testing.T, was string, l wiringLine) string {
	t.Helper()
	steps := strings.Split(strings.TrimPrefix(l.Place.At, "/"), "/")
	entry := l.Place.How == "entry"
	if ext := filepath.Ext(l.Place.File); ext == ".yml" || ext == ".yaml" {
		key := steps[0]
		if len(steps) != 1 || strings.Contains("\n"+was, "\n"+key+":") {
			t.Fatalf("no way to put %q at %s of %s:\n%s", l.Text, l.Place.At, l.Place.File, was)
		}
		if entry {
			return was + key + ":\n  - " + l.Text + "\n"
		}
		return was + key + ": " + l.Text + "\n"
	}
	doc := map[string]any{}
	if was != "" {
		if err := json.Unmarshal([]byte(was), &doc); err != nil {
			t.Fatalf("%s is no JSON object: %v", l.Place.File, err)
		}
	}
	in := doc
	for _, step := range steps[:len(steps)-1] {
		next, ok := in[step].(map[string]any)
		if !ok {
			next = map[string]any{}
			in[step] = next
		}
		in = next
	}
	last := steps[len(steps)-1]
	if entry {
		list, _ := in[last].([]any)
		in[last] = append(list, l.Text)
	} else {
		in[last] = l.Text
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(data) + "\n"
}

// toolOutput is what the tool says of the project at dir, run as init's CI line says, else as its plugin's manifest
// does. A tool that finds something ends red, so its exit is not asked.
func toolOutput(t *testing.T, dir string, host []string, tool string, lines []wiringLine) string {
	t.Helper()
	line := map[string]string{
		"tsc":               "node_modules/.bin/tsc --noEmit",
		"ast-grep":          "node_modules/.bin/ast-grep scan",
		"golangci-lint":     "golangci-lint run --config .gragas/presets/golangci-lint/.golangci.yml",
		"markdownlint-cli2": `node_modules/.bin/markdownlint-cli2 "**/*.md" "#node_modules"`,
	}[tool]
	for _, l := range lines {
		if l.Kind == "ci" && l.Tool == tool {
			line = l.Text
		}
	}
	out, err := pasted(t, dir, host, line)
	t.Logf("%s in %s: %q: %v\n%s", tool, dir, line, err, out)
	return out
}

// pasted runs a printed line in dir in a shell whose environment is host alone.
func pasted(t *testing.T, dir string, host []string, line string) (string, error) {
	t.Helper()
	// the line is read from stdin: a line gragas printed, run on a hosted runner alone
	out, code, err := toItsEnd(t, proc.Cmd{Path: shPath(t), Dir: dir, Env: host, Drain: 10 * time.Second, Stdin: strings.NewReader(line + "\n")})
	if err == nil && code != 0 {
		err = fmt.Errorf("exit status %d", code)
	}
	return out, err
}

// shPath is the sh a printed line is read by.
func shPath(t *testing.T) string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

// toItsEnd runs c to its end and gives what it wrote, then its exit code.
func toItsEnd(t *testing.T, c proc.Cmd) (string, int, error) {
	t.Helper()
	c.Timeout, c.MaxOutput = 5*time.Minute, 4<<20
	res, err := proc.Run(t.Context(), c)
	return string(res.Stdout) + string(res.Stderr), res.Code, err
}
