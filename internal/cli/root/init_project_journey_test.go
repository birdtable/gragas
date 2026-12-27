package root

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// servedWiring is one of the five served tools as the journey's release ships
// it: its manifest's wiring, the files its build names and the recorded answer
// of the served plugin.
type servedWiring struct {
	tool, answer, wiring string
	// own is the build's member that names the project's own file, which a
	// tool that does not extend has
	own             string
	names, requires []string
}

const journeyLocates = `, "resolve_from": "node_modules", "locate": {"manifest": "package.json", "name": "/name", "version": "/version"}`

func servedWirings() []servedWiring {
	return []servedWiring{
		{tool: "eslint", answer: "eslint", wiring: `"delivery": "extend", "extends": true` + journeyLocates,
			names: []string{"eslint.config.mjs", "eslint.shown.json"}, requires: []string{"typescript-eslint",
				"@eslint-community/eslint-plugin-eslint-comments", "@tanstack/eslint-plugin-query", "eslint-plugin-import-x",
				"eslint-plugin-jsx-a11y-x", "eslint-plugin-react", "@eslint-react/eslint-plugin", "eslint-plugin-react-hooks",
				"eslint-plugin-react-you-might-not-need-an-effect", "eslint-plugin-zod", "@vitest/eslint-plugin",
				"eslint-plugin-check-file", "eslint-plugin-i18next", "eslint-plugin-react-refresh", "eslint-plugin-storybook"}},
		{tool: "tsc", answer: "tsc-packages", wiring: `"delivery": "extend", "extends": true` + journeyLocates,
			names: []string{"tsconfig.json", "tsc.shown.json"}},
		{tool: "ast-grep", answer: "ast-grep", wiring: `"delivery": "place", "extends": true, "place": ["rules.yml"], "setting": {"file": "rules.yml", "at": "/ruleDirs", "form": "list"}`,
			names: []string{"rules.yml", "shown.json"}},
		{tool: "markdownlint-cli2", answer: "markdownlint-cli2", wiring: `"delivery": "place", "extends": true, "place": ["shared.markdownlint.jsonc"], "setting": {"file": "shared.markdownlint.jsonc", "argv": ["--config", "{file}"]}`,
			names: []string{"shared.markdownlint.jsonc", "shown.json"}},
		{tool: "golangci-lint", wiring: `"delivery": "place", "extends": false, "place": ["golangci.yml"], "setting": {"file": "golangci.yml", "argv": ["run", "--config", "{file}"]}`,
			names: []string{"golangci.yml"}, own: `, "own": "project.yml"`},
	}
}

// TestTheJourneyOfAProjectWithTheFiveServedToolsEndsDone: what a person does
// and nothing else. Init is planned, then applied in an empty project; each
// line it printed is put in the config it names, as printed; check ends done.
// It ends the same with the release's npm package installed as without it, and
// without it says nothing of an installed build.
func TestTheJourneyOfAProjectWithTheFiveServedToolsEndsDone(t *testing.T) {
	t.Parallel()
	ship := map[string]string{}
	for _, s := range servedWirings() {
		mod := "\x00asm\x01\x00\x00\x00" + s.tool
		names := `["` + strings.Join(s.names, `", "`) + `"]`
		var requires []string
		for _, r := range s.requires {
			requires = append(requires, `{"name": "`+r+`", "versions": ">=1.0.0 <100.0.0"}`)
		}
		ship["plugins/"+s.tool+"/1.0.0/plugin.json"] = `{"contract": 4, "needs": [], "kind": "tool", "name": "` + s.tool + `", "version": "1.0.0", "tool": "` + s.tool +
			`", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries", "build"], ` + s.wiring + `, "warning": false, "build": {"names": ` + names +
			`, "inputs": [], "mark": false` + s.own + `, "requires": [` + strings.Join(requires, ",") + `]}, "programs": [{"id": "` + s.tool + `", "path": "bin/` + s.tool +
			`", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
		ship["plugins/"+s.tool+"/1.0.0/plugin.wasm"] = mod
	}
	ship["presets/golangci-lint/golangci.yml"] = "version: \"2\"\n"
	ship["presets/ast-grep/rules.yml"] = "# rules\n"
	ship["presets/markdownlint-cli2/shared.markdownlint.jsonc"] = "{}\n"
	for name, installed := range map[string]bool{"with no package installed": false, "with the release's package installed": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, maps.Clone(ship), "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base")
			w := j.sc.out
			// one package below, so that tsc is asked for a file of each
			pkg := map[string]string{"apps/web/.gragas/manifest.json": "{\"format\":1,\"parts\":[\"base\"]}\n"}
			// the in-memory world's mark of a repository, which a person's git init makes
			files := maps.Clone(pkg)
			files[".git"] = "gitdir: elsewhere\n"
			w.Seed(".", files)
			// check opens a folder of the machine's own
			w.Seed("/", map[string]string{})
			w.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}, Index: pkg})
			for _, s := range servedWirings() {
				answer := `{"files": [{"folder": "", "path": "golangci.yml", "text": "version: \"2\"\n", "role": "built"}], "lines": []}`
				if s.answer != "" {
					// the answer the served plugin's case records, kept beside
					// the core's own test of it
					answer = readFile(t, "../../core/api/testdata/recorded/"+s.answer+".json")
				}
				err := w.InstallRecorded(j.root, []byte(ship["plugins/"+s.tool+"/1.0.0/plugin.json"]),
					[]byte(ship["plugins/"+s.tool+"/1.0.0/plugin.wasm"]), []byte(answer))
				if err != nil {
					t.Fatalf("%s: %v", s.tool, err)
				}
			}
			if code := j.run(); code != 6 {
				t.Fatalf("the plan: exit %d\n%s", code, j.told())
			}
			out, shown := len(j.sc.output()), len(sayOf(j))
			// since is what the runs after the last mark said
			since := func() string { return j.sc.output()[out:] + sayOf(j)[shown:] }
			// the plan says each line a config needs, and --apply says each again
			plan, planned := j.sc.output()+sayOf(j), slices.Clone(j.p.Args)
			j.p.Args = slices.Concat(planned, []string{"--apply"})
			before := len(j.sc.out.Said)
			if code := j.run(); code != 0 {
				t.Fatalf("init --apply: exit %d\n%s", code, j.told())
			}
			applied := strings.Join(j.sc.out.Said[before:], "\n")
			for _, line := range printedLine.FindAllString(plan, -1) {
				if !strings.Contains(applied, line) {
					t.Errorf("init --apply does not say %q", line)
				}
			}
			addPrintedLines(t, j, plan)
			if installed {
				build := maps.Clone(ship)
				build[rulebookFile], build["package.json"] = releaseFile(demoBundle(t)), "{\"name\": \"demo\", \"version\": \"1.0.0\"}\n"
				write(t, j, packageAt("node_modules/demo", build))
			}
			j.p.Args = append(planned[:slices.Index(planned, "init")], "check")
			out, shown = len(j.sc.output()), len(sayOf(j))
			code := j.run()
			said := since()
			if code != 0 || j.sc.closing() != model.Done {
				t.Fatalf("check: exit %d, %q\n%s", code, j.sc.closing(), said)
			}
			// The book binds nothing in play, so a failed build ends nothing.
			if strings.Contains(said, "were not held") {
				t.Errorf("check could not hold the placed files:\n%s", said)
			}
			if !installed && strings.Contains(said, "installed build") {
				t.Errorf("with no package installed, check speaks of an installed build:\n%s", said)
			}
		})
	}
}

// printedLine is one line init says a config needs: its text, then the file.
var printedLine = regexp.MustCompile(`needs a line, which gragas never writes: (.+?) goes in (?:a line among the imports at the top of|an entry of the list at \S+ in|an entry of the list|the value at \S+ in) (\S+?)(?: exports)?, which`)

// addPrintedLines writes each config the run named, holding every line it
// printed for it exactly as printed, in the form the run said it goes in. It
// fails unless the lines are those of the five tools.
func addPrintedLines(t *testing.T, j *journalProcess, said string) {
	t.Helper()
	got := map[string][]string{}
	for _, m := range printedLine.FindAllStringSubmatch(said, -1) {
		if !slices.Contains(got[m[2]], m[1]) {
			got[m[2]] = append(got[m[2]], m[1])
		}
	}
	files := map[string]string{}
	for file, lines := range got {
		switch {
		case file == "eslint.config.mjs" && len(lines) == 2:
			files[file] = lines[0] + "\n\nexport default [\n  " + lines[1] + "\n];\n"
		case file == "sgconfig.yml" && len(lines) == 1:
			files[file] = "ruleDirs:\n  - " + lines[0] + "\n"
		case len(lines) == 1:
			files[file] = "{\n  \"extends\": " + lines[0] + "\n}\n"
		}
	}
	want := []string{".markdownlint.jsonc", "apps/web/tsconfig.json", "eslint.config.mjs", "sgconfig.yml", "tsconfig.json"}
	if have := slices.Sorted(maps.Keys(files)); !slices.Equal(have, want) {
		t.Fatalf("init named lines for %v, want %v:\n%s", have, want, said)
	}
	write(t, j, files)
}

// packageAt is files with each path below dir.
func packageAt(dir string, files map[string]string) map[string]string {
	out := map[string]string{}
	for p, data := range files {
		out[dir+"/"+p] = data
	}
	return out
}

// write puts each file in the project, beside what is already there.
func write(t *testing.T, j *journalProcess, files map[string]string) {
	t.Helper()
	for p, data := range files {
		if err := j.sc.out.Ports().Writer.Replace(j.root, p, []byte(data)); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
	}
}
