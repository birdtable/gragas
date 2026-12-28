package root

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// presetNamed is the tool of the presets below, on endingsList.
const presetNamed = "zorbquux"

// presetBook is a rulebook whose one preset file is presetNamed's, and is there
// with a first line that holds the name behind a character that is escaped.
func presetBook(t *testing.T) *journalProcess {
	t.Helper()
	j := initProcess(t, map[string]string{
		".git": "gitdir: x\n",
		"book/rulebook.yaml": "format: 3\nname: example\nversion: 1.0.0\nkind: base\nlicences:\n  rules: CC-BY-4.0\nlanguage: en\nowners: [team-a]\n" +
			"governance:\n  contribution: open\n  decision_required: false\n  trial_releases: 1\n  review_days: 30\n",
		"book/structure.yaml": "format: 3\nlayers:\n  - slug: language\n    name: Language\n    parts:\n      - slug: go\n        name: Go\n        concerns:\n          - slug: errors\n            name: Errors\nkinds: []\n",
		"book/sources.yaml":   "format: 3\nsources:\n  - slug: effective-go\n    kind: guide\n    title: Effective Go\n    locator: https://go.dev/doc/effective_go\n",
		"book/language/go/rules/errors.yaml": "format: 3\npart: go\nconcern: errors\nrules:\n  - id: go.errors.1\n    statement: Wrap an error.\n    strength: must\n    status: active\n    origin: authored\n" +
			"    sources:\n      - ref: effective-go\n        backs: rule\n    pairs:\n      - number: 1\n        target: source\n" +
			"    bindings:\n      - tool: " + presetNamed + "\n        target: source\n        key: wrap-errors\n        value: true\n        severity: error\n",
		"presets/" + presetNamed + "/standin.conf": "x\u202e" + presetNamed + "\n",
	})
	j.sc.out.SeedSchemas("v3/rules.schema.json", "v3/rule.schema.json", "v3/block.schema.json", "v3/sources.schema.json", "v3/decisions.schema.json", "v3/defs.schema.json")
	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Extends = presetNamed, true
	j.sc.out.PluginsOf().Install(string(j.root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
	return j
}

// presetPinned is a project whose lock holds a placed file of presetNamed that
// its release places no more.
func presetPinned(t *testing.T) *journalProcess {
	t.Helper()
	const lock = ".gragas/lock.json"
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	const none = `"tools":[]`
	held := j.file(lock)
	if !strings.Contains(held, none) {
		t.Fatalf("the lock holds a tool's file already:\n%s", held)
	}
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath),
		lock: strings.Replace(held, none, `"tools":[{"digest":"sha256:`+strings.Repeat("0", 64)+`","path":".gragas/presets/`+presetNamed+`/a.conf"}]`, 1)})
	return j
}

// TestPresetsAnswerHidesAListedName: what preset and preset --check say of each
// file, on the screen and in the document, in a rulebook and in a project, hides
// a listed name; and a list that cannot be read ends each not ready, with nothing
// of the answer said.
// Risk: a private name read from a check's screen, or from the document a job
// keeps. Planted: the report drawn and answered as it was made, and an unread
// list taken for none.
func TestPresetsAnswerHidesAListedName(t *testing.T) {
	t.Parallel()
	for where, c := range map[string]struct {
		made  func(t *testing.T) *journalProcess
		says  string
		check int // the code --check ends with
	}{
		"a rulebook": {presetBook, "presets/<name>/standin.conf", exit.Findings},
		"a project":  {presetPinned, ".gragas/presets/<name>/a.conf", exit.Findings},
	} {
		for list, unread := range map[string]bool{endingsList: false, "(\n": true} {
			for _, args := range [][]string{{"preset", "--check"}, {"preset", "--check", "--json"}, {"preset", "--json"}, {"preset", "--apply", "--json"}} {
				t.Run(strings.Join(append([]string{where}, args...), " ")+map[bool]string{true: ", unread"}[unread], func(t *testing.T) {
					t.Parallel()
					j := c.made(t)
					before := len(j.told() + sayOf(j))
					names := filepath.Join(t.TempDir(), "names")
					j.sc.out.SeedOutside(names, list)
					j.p.Config.NamesFile = names
					var out strings.Builder
					j.p.Args, j.p.Stdout = args, &out
					code := j.run()
					all := (j.told() + sayOf(j))[before:] + strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(out.String())
					want, says := map[string]int{"--check": c.check, "--json": exit.Declined, "--apply": exit.Done}[args[1]], c.says
					if unread {
						want, says = exit.NotReady, "the names file"
					}
					if code != want || strings.Contains(all, presetNamed) || !strings.Contains(all, says) {
						t.Errorf("exit %d, want %d; %q is said, or %q is not:\n%s", code, want, presetNamed, says, all)
					}
					if args[len(args)-1] != "--json" {
						return
					}
					var r coreapi.Result
					if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
						t.Fatalf("%v in:\n%s", err, all)
					}
					if (r.Data == nil) != unread {
						t.Errorf("the document's data is %v, with a list that is unread: %t", r.Data, unread)
					}
				})
			}
		}
	}
}

// presetShipped is the files of a release that places one of presetNamed's, and
// ships its plugin.
func presetShipped() map[string]string {
	const at = "plugins/" + presetNamed + "/1.0.0/"
	mod := "\x00asm\x01\x00\x00\x00" + presetNamed
	return map[string]string{
		"presets/" + presetNamed + "/standin.conf": "lines\n",
		at + "plugin.wasm":                         mod,
		at + "plugin.json": `{"contract":4,"needs":[],"kind":"tool","name":"` + presetNamed + `","version":"1.0.0","tool":"` + presetNamed + `","tool_versions":">=1.0.0 <2.0.0",` +
			`"targets":["source"],"provides":["entries","build"],"build":{"names":["standin.conf"],"inputs":["standin.conf"],"mark":false,"own":"project.json"},"delivery":"place","extends":false,"warning":false,"place":["standin.conf"],` +
			`"setting":{"file":"standin.conf","argv":["--config","{file}"]},"programs":[{"id":"` + presetNamed + `","path":"bin/standin","version_argv":["--version"],"versions":">=1.0.0 <2.0.0"}],` +
			`"wasm":"` + digest.Prefixed([]byte(mod)) + `"}` + "\n",
	}
}

// presetOwn is a project whose release places a file of presetNamed's, and
// which keeps its own settings for that tool, files. The tool's plugin is
// installed and nobody approved it.
func presetOwn(t *testing.T, files map[string]string) *journalProcess {
	t.Helper()
	const lock = ".gragas/lock.json"
	j, _ := releasedInit(t, presetShipped(), "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply")
	j.sc.out.ShipsBuilds(string(j.root), presetShipped())
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	seeded := map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), lock: j.file(lock)}
	maps.Copy(seeded, files)
	j.sc.out.Seed(".", seeded)
	p := porttest.NewStandinPlugin()
	p.Facts.Name, p.Facts.Tool, p.OpenErr = presetNamed, presetNamed, port.ErrNotApproved
	j.sc.out.PluginsOf().Install(string(j.root), model.PluginRef{Name: presetNamed, Version: "1.0.0"}, p)
	return j
}

// TestPresetsLineToTypeIsNotGivenWithAListedName: a preset that stops on a
// plugin nobody approved gives its own help where the line that approves it
// holds a listed name, and advice keeps its words with the name hidden. With no
// list, or another name on it, both are said whole.
// Risk: a line with <name> in it, which no shell runs as it is meant, given as
// the one to type. Planted: every stop's way on taken for advice, and none.
func TestPresetsLineToTypeIsNotGivenWithAListedName(t *testing.T) {
	t.Parallel()
	const own = ".gragas/presets/" + presetNamed + "/project.json"
	line := "gragas plugin approve " + presetNamed + "@1.0.0"
	advice := "mend " + own + ", or move it away to do without its settings, then type gragas preset"
	for name, c := range map[string]struct {
		files       map[string]string
		list        string
		code        int
		says, never string
	}{
		"the line, no list":        {map[string]string{own: "{}\n"}, "", exit.NotReady, line, "--help"},
		"the line, another name":   {map[string]string{own: "{}\n"}, "quuxzorb\n", exit.NotReady, line, "--help"},
		"the line, its name":       {map[string]string{own: "{}\n"}, presetNamed + "\n", exit.NotReady, "gragas preset --help", "plugin approve"},
		"the line, its whole name": {map[string]string{own: "{}\n"}, "^" + presetNamed + "$\n", exit.NotReady, "gragas preset --help", "plugin approve"},
		"the advice, no list":      {map[string]string{own + "/a": "{}\n"}, "", exit.Refused, advice, "--help"},
		"the advice, another name": {map[string]string{own + "/a": "{}\n"}, "quuxzorb\n", exit.Refused, advice, "--help"},
		"the advice, its name":     {map[string]string{own + "/a": "{}\n"}, presetNamed + "\n", exit.Refused, strings.ReplaceAll(advice, presetNamed, "<name>"), "--help"},
		// "away" is one of the advice's own words, so the ending hides it, not the refusal
		"the advice, a word of it": {map[string]string{own + "/a": "{}\n"}, presetNamed + "\naway\n", exit.Refused, "or move it <name> to do without its settings, then type gragas preset", "--help"},
	} {
		for _, args := range [][]string{{"preset", "--check"}, {"preset"}, {"preset", "--apply"}} {
			t.Run(name+", "+strings.Join(args, " "), func(t *testing.T) {
				t.Parallel()
				j := presetOwn(t, c.files)
				if c.code == exit.Refused {
					j.sc.out.ShipsBuilds(string(j.root), presetShipped())
				}
				before := len(j.told() + sayOf(j))
				if c.list != "" {
					names := filepath.Join(t.TempDir(), "names")
					j.sc.out.SeedOutside(names, c.list)
					j.p.Config.NamesFile = names
				}
				j.p.Args = args
				code := j.run()
				all := (j.told() + sayOf(j))[before:]
				if code != c.code || !strings.Contains(all, c.says) || strings.Contains(all, c.never) {
					t.Errorf("exit %d, want %d; %q is not said, or %q is:\n%s", code, c.code, c.says, c.never, all)
				}
				if hidden := strings.Contains(c.list, presetNamed); hidden == strings.Contains(all, presetNamed) {
					t.Errorf("%q is hidden: %t, want %t:\n%s", presetNamed, !hidden, hidden, all)
				}
			})
		}
	}
}

// TestAFreshCopyIsNotAskedOfOverAListedLine: preset --fresh at a terminal, over
// a changed placed file with a listed name in a line that goes, shows the plan
// with the name hidden, asks nothing, writes nothing and names no flag.
// Risk: a yes to a line that was not shown, and the line lost. Planted: the
// masked words as the plan's own lines.
func TestAFreshCopyIsNotAskedOfOverAListedLine(t *testing.T) {
	t.Parallel()
	const listed, at = "quuxzorb", ".gragas/presets/" + presetNamed + "/standin.conf"
	const mine = "keep " + listed + "\n"
	j, _ := releasedInit(t, presetShipped(), "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--apply")
	j.sc.out.ShipsBuilds(string(j.root), presetShipped())
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json"), at: mine})
	names := filepath.Join(t.TempDir(), "names")
	j.sc.out.SeedOutside(names, listed+"\n")
	j.p.Config.NamesFile = names
	j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"y"}})
	lines, screens := len(j.sc.out.Said), len(j.sc.out.Shown)
	j.p.Args = []string{"preset", "--fresh"}
	code := j.run()
	all := strings.Join(j.sc.out.Said[lines:], "\n")
	for _, s := range j.sc.out.Shown[screens:] {
		all += "\n" + said(s)
	}
	if code != exit.Declined || strings.Contains(all, listed) || !strings.Contains(all, "<name>") || !strings.Contains(all, "can't be shown under the names list") {
		t.Errorf("exit %d, want %d with the plan shown masked and nothing asked:\n%s", code, exit.Declined, all)
	}
	if strings.Contains(all, "--apply") {
		t.Errorf("--apply is named, which --fresh does not go with:\n%s", all)
	}
	if got := j.file(at); got != mine {
		t.Errorf("the file holds %q, want it as it was", got)
	}
}
