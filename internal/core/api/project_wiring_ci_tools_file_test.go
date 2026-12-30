package coreapi

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// releasedAs are manifests as the release ships them: a program installed with
// go, one npm installs whose grant names no package, and one it names.
func releasedAs() map[string]plugin.Tool {
	goRun, astRun, esRun := "golangci-lint run", "node_modules/.bin/ast-grep scan", "node_modules/.bin/eslint ."
	vet := "go vet ./..."
	return map[string]plugin.Tool{
		"go": {
			Programs: []plugin.Program{{Found: &plugin.ProgramFound{ID: "go"}}},
			Wiring:   &plugin.Wiring{RunLine: &vet, Install: []string{"go", "get", "-tool", "example.com/checks@v1.0.0"}},
		},
		"golangci-lint": {
			Programs: []plugin.Program{{At: &plugin.ProgramAt{ID: "golangci-lint", Path: ".tools/bin/golangci-lint"}}},
			Wiring: &plugin.Wiring{RunLine: &goRun, Install: []string{"go", "install",
				"github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0"}},
		},
		"ast-grep": {
			Programs: []plugin.Program{{At: &plugin.ProgramAt{ID: "ast-grep", Path: ".tools/bin/ast-grep"}}},
			Wiring:   &plugin.Wiring{RunLine: &astRun, Install: []string{"npm", "install", "--save-dev", "--save-exact", "@ast-grep/cli@0.51.0"}},
		},
		"eslint": {
			Programs: []plugin.Program{{Script: &plugin.ProgramScript{ID: "eslint", Manifest: "node_modules/eslint/package.json", Interpreter: "node"}}},
			Wiring: &plugin.Wiring{RunLine: &esRun, Install: []string{"npm", "install", "--save-dev", "--save-exact",
				"--legacy-peer-deps", "eslint@10.16.0", "@eslint/js@10.0.1"}},
		},
		"vale": {Programs: []plugin.Program{{At: &plugin.ProgramAt{ID: "vale", Path: ".tools/bin/vale"}}}},
	}
}

// TestTheWorkflowInstallsEachProgramCheckAsksForAndNamesIt: init's lines, made
// from the release's manifests, then the filled file. check takes a program
// from tool-paths, or the tools file, and from no PATH and no folder below the
// project. Risk: a job whose own check finds no linter it installed, a step
// that starts a file no step installed, or a step check no longer counts.
func TestTheWorkflowInstallsEachProgramCheckAsksForAndNamesIt(t *testing.T) {
	t.Parallel()
	const (
		goOwn      = `"go@$(go env GOVERSION | cut -c3-)": "$(command -v go)"`
		unaudited  = "- run: | # zizmor: ignore[adhoc-packages]\n          "
		astInstall = `npm install --prefix "$RUNNER_TEMP/gragas-tools/ast-grep" @ast-grep/cli@0.51.0`
		astEntry   = `"ast-grep@0.51.0": "$RUNNER_TEMP/gragas-tools/ast-grep/node_modules/.bin/ast-grep"`
		esInstall  = `npm install --prefix "$RUNNER_TEMP/gragas-tools/eslint" eslint@10.16.0` + "\n"
		esEntry    = `"eslint@10.16.0": "$RUNNER_TEMP/gragas-tools/eslint/node_modules/.bin/eslint"`
	)
	goEntry := `"golangci-lint@2.15.0": "` + ShippedWords().read.GoBin[0] + `golangci-lint"`
	for name, c := range map[string]struct {
		tools      []string
		files      map[string]string
		has, hasNo []string
		// the step that puts the project's packages there, before each step that starts a file of one
		ownInstall string
	}{
		"a Go project": {
			tools:      []string{"ast-grep", "go", "golangci-lint"},
			files:      map[string]string{".git": "", "go.mod": "module a\n"},
			has:        []string{"golangci-lint@v2.15.0", goOwn, goEntry, unaudited + astInstall, astEntry, "setup-node"},
			ownInstall: "          npm ci\n",
		},
		"a TypeScript project with a lock file": {
			tools: []string{"ast-grep", "eslint"},
			files: map[string]string{".git": "", "package.json": "{}", "package-lock.json": "{}"},
			has:   []string{unaudited + astInstall, astEntry, esInstall, esEntry},
			hasNo: []string{"<the install"},
			// eslint keeps npm's waiver of its peer check, which npm ci then needs too
			ownInstall: "          npm ci --legacy-peer-deps\n",
		},
		"a project with no package manager": {
			tools:      []string{"eslint"},
			files:      map[string]string{".git": ""},
			has:        []string{esInstall, esEntry},
			ownInstall: "          npm ci --legacy-peer-deps\n",
		},
		"a project with no such tool": {
			tools: []string{"vale"},
			files: map[string]string{".git": ""},
			hasNo: []string{"tools.json", "gragas-tools", "npm "},
		},
	} {
		w := porttest.NewWorld(t)
		root := w.Seed("proj", c.files)
		released := releasedAs()
		lines, err := ProjectWiringOf(context.Background(), w.Ports(), ProjectWiringAsk{
			Root: root, Tools: c.tools, Released: released, Words: ShippedWords(), Line: plainWords,
		})
		if err != nil {
			t.Fatal(err)
		}
		f := &ciFacts{tree: w.Ports().Tree, root: root, workflow: ShippedWords().read.Workflow,
			goPath: goPathWrite(ShippedWords().read),
			goBin:  ShippedWords().read.GoBin, fileStep: ShippedWords().read.ToolsFile, read: true, noPlugin: true, released: released}
		got := f.whole(lines)
		at := slices.IndexFunc(got.Files, func(file model.WiringFile) bool { return file.File == ownWorkflow })
		if at < 0 {
			t.Fatalf("%s: no workflow: %+v", name, got)
		}
		text := got.Files[at].Text
		for _, s := range c.has {
			if !strings.Contains(text, s) {
				t.Errorf("%s: no %q in\n%s", name, s, text)
			}
		}
		for _, s := range c.hasNo {
			if strings.Contains(text, s) {
				t.Errorf("%s: holds %q in\n%s", name, s, text)
			}
		}
		if c.ownInstall != "" {
			at, scan := strings.Index(text, c.ownInstall), strings.Index(text, "          node_modules/.bin/")
			if at < 0 || scan < at {
				t.Errorf("%s: want %q before the first file of node_modules:\n%s", name, c.ownInstall, text)
			}
		}
		// check counts the steps after those this adds as run
		words := ShippedWords().read
		asked := []string{"gragas check --ci"}
		for _, tool := range c.tools {
			if run := released[tool].Wiring; run != nil {
				asked = append(asked, *run.RunLine)
			}
		}
		for _, line := range asked {
			if run := words.ReadCIRun(ownWorkflow, []byte(text), line, "."); !run.Held {
				t.Errorf("%s: check does not count %q: %+v\n%s", name, line, run, text)
			}
		}
	}
}

// TestTwoToolsThatStartGoNameItOnce: a release with two tools that start go
// gets a tools file gragas reads. Risk: the same key twice, which refuses the
// whole file, so check finds no program the job installed.
func TestTwoToolsThatStartGoNameItOnce(t *testing.T) {
	t.Parallel()
	released := releasedAs()
	tested := "go test ./..."
	second := released["go"]
	second.Wiring = &plugin.Wiring{RunLine: &tested, Install: second.Wiring.Install}
	released["go-second"] = second
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{".git": "", "go.mod": "module a\n"})
	lines, err := ProjectWiringOf(context.Background(), w.Ports(), ProjectWiringAsk{
		Root: root, Tools: []string{"go", "go-second"}, Released: released, Words: ShippedWords(), Line: plainWords,
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &ciFacts{tree: w.Ports().Tree, root: root, workflow: ShippedWords().read.Workflow,
		goPath: goPathWrite(ShippedWords().read),
		goBin:  ShippedWords().read.GoBin, fileStep: ShippedWords().read.ToolsFile, read: true, noPlugin: true, released: released}
	got := f.whole(lines)
	at := slices.IndexFunc(got.Files, func(file model.WiringFile) bool { return file.File == ownWorkflow })
	if at < 0 {
		t.Fatalf("no workflow: %+v", got)
	}
	_, rest, opened := strings.Cut(got.Files[at].Text, "<<EOF\n")
	body, _, closed := strings.Cut(rest, "EOF\n")
	if !opened || !closed {
		t.Fatalf("no tools file in\n%s", got.Files[at].Text)
	}
	// what the step's shell puts in place of its two words
	body = strings.NewReplacer("$(go env GOVERSION | cut -c3-)", "1.27.5", "$(command -v go)", "/usr/local/go/bin/go").Replace(body)
	// the reader of the tools file refuses a key written twice, and is above
	// this layer: the same parse is asked here
	v, err := ordered.ParseJSONFile([]byte(body))
	if err != nil {
		t.Fatalf("%v, of\n%s", err, body)
	}
	doc, _ := v.(*ordered.Map)
	if doc == nil {
		t.Fatalf("not a table:\n%s", body)
	}
	table, _ := doc.Get("tools")
	tools, _ := table.(*ordered.Map)
	if tools == nil || len(tools.Repeats()) != 0 || !slices.Equal(tools.Keys(), []string{"go@1.27.5"}) {
		t.Errorf("want go@1.27.5 once:\n%s", body)
	}
}

// TestOnlyAnInstallAtExactVersionsLeavesTheAuditOut: the comment stands where
// every package of the step is at one exact version, and nowhere else. Risk: a
// printed job that silences zizmor where it is right.
func TestOnlyAnInstallAtExactVersionsLeavesTheAuditOut(t *testing.T) {
	t.Parallel()
	for line, left := range map[string]bool{
		"npm install -g a@1.0.0":               true,
		"pnpm add -g @s/a@1.0.0 b@2.0.0-rc.1":  true,
		`npm install --prefix "$T/a" a@1.0.0`:  true,
		"npm install -g a@latest":              false,
		"npm install -g a@1":                   false,
		"npm install -g a":                     false,
		"npm install -g @s/a":                  false,
		"npm install -g a@1.0.0 b":             false,
		`npm install --prefix "$T/a" a@latest`: false,
	} {
		for _, fill := range []ciFill{{Global: []string{line}}, {Outside: []string{line}}} {
			text := filledWorkflow(shippedWorkflow(t), fill)
			want := runStep(line)
			if left {
				want = installsByName + block([]string{line})
			}
			if !strings.Contains(text, want) || strings.Contains(text, "ignore[adhoc-packages]") != left {
				t.Errorf("%s: want %q in\n%s", line, want, text)
			}
		}
	}
}

// TestTheToolsFileNeverOverwritesOne: the step ends where a file is there.
// Risk: a job on a runner that keeps its account loses the tools file a person
// wrote.
func TestTheToolsFileNeverOverwritesOne(t *testing.T) {
	t.Parallel()
	words := ShippedWords().read
	text := filledWorkflow(shippedWorkflow(t), ciFill{Machine: []string{`"a@1.0.0": "a"`}, FileStep: words.ToolsFile})
	// the line that names the account's folder is the words' own
	named := slices.IndexFunc(words.ToolsFile, func(line string) bool { return strings.Contains(line, "config=") })
	for _, s := range []string{"set -eC", "umask 022", words.ToolsFile[max(named, 0)], `"a@1.0.0": "a"`, `cat > "$config/tools.json" <<EOF`} {
		if !strings.Contains(text, s) {
			t.Errorf("no %q in\n%s", s, text)
		}
	}
}

// TestAPackageNoLineNamesKeepsItsPlace: a grant that names no package and an
// install of two says which of them holds the program nowhere. Risk: a tools
// file that names a program no step installed.
func TestAPackageNoLineNamesKeepsItsPlace(t *testing.T) {
	t.Parallel()
	var fill ciFill
	fill.takeProgram("two", plugin.Tool{
		Programs: []plugin.Program{{At: &plugin.ProgramAt{ID: "two", Path: ".tools/bin/two"}}},
		Wiring:   &plugin.Wiring{Install: []string{"npm", "install", "--save-dev", "one@1.0.0", "other@1.0.0"}},
	})
	if len(fill.Machine) != 0 || len(fill.Outside) != 0 || len(fill.Others) != 1 {
		t.Errorf("%+v", fill)
	}
}
