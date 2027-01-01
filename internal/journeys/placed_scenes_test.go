package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// broken is a file a tool must find, run from the folder at.
type broken struct {
	tool, at, file, text string
	// says is what the tool's own output holds for this break.
	says string
}

// The projects of a repository's folder, and what gragas check and each tool's own line must say of them with the
// real plugins and linters. real_plugins_placed_test.go holds them to it.

// scene is a repository and what must hold of it once every line init prints in
// each folder of projects has been followed and check there has ended 0.
type scene struct {
	name     string
	files    map[string]string
	projects []string
	// steps are command lines a CI step at the root takes because check's own row prints them: init prints no CI
	// line for a Go tool in a folder with no go.mod.
	steps []string
	// asked does the rest of what check's rows ask of a person before it ends 0.
	asked func(t *testing.T, dir string, env map[string]string)
	// found are planted after check has ended 0; each tool names its file.
	found []broken
	// silent are planted with them: no tool run from its folder names the file.
	silent []broken
	// weaker are lines added one at a time; check in its folder then ends 1 and
	// a finding names the file.
	weaker []broken
	// unheld are folders check names a not-checked row for and never counts as held.
	unheld []broken
}

const (
	goMod    = "module example.invalid/svc\n\ngo 1.25\n"
	goMain   = "package main\n\nfunc main() {}\n"
	unchecks = "package main\n\nimport \"os\"\n\nfunc drop() { os.Remove(\"x\") }\n"
	tsMain   = "export const one = 1;\n"
	tsBreak  = "export const two: number = \"two\";\n"
	noLang   = "# Title\n\n```\ncode\n```\n"
	manifest = `{"name":"example","private":true}` + "\n"
	strictTS = `{"compilerOptions":{"strict":true},"include":["src"]}` + "\n"
)

func scenes() []scene {
	return []scene{
		{
			name:     "one project in svc",
			projects: []string{"svc"},
			files: map[string]string{
				"svc/go.mod": goMod, "svc/main.go": goMain,
				"svc/package.json": manifest, "svc/tsconfig.json": strictTS, "svc/src/one.ts": tsMain,
				"svc/README.md": "# Title\n",
			},
			found: []broken{
				{tool: "tsc", at: "svc", file: "src/two.ts", text: tsBreak, says: "TS2322"},
				{tool: "ast-grep", at: "svc", file: "src/three.ts", text: "console.log(1);\n", says: "no-console"},
				{tool: "markdownlint-cli2", at: "svc", file: "docs.md", text: noLang, says: "MD040"},
				{tool: "golangci-lint", at: "svc", file: "drop.go", text: unchecks, says: "errcheck"},
			},
		},
		{
			// svc2 is a second project with no exclusion and no exemption, and the
			// same folder name below it: what svc leaves out stays found there.
			name:     "golangci-lint with a path left out and an exemption",
			projects: []string{"svc", "svc2"},
			files: map[string]string{
				"svc/go.mod": goMod, "svc/main.go": goMain, "svc/gen/doc.go": "package gen\n",
				"svc/.golangci.yml": "version: \"2\"\nlinters:\n  exclusions:\n    paths:\n      - ^gen/\n",
				"svc/gate/exemptions.json": `{"exemptions":[{"path":"gen/**","rule":"go.errors.1",` +
					`"reason":"written by a generator","owner":"team-a","expires":"2099-01-01","exit":"go.mod"}]}` + "\n",
				"svc2/go.mod": strings.Replace(goMod, "svc", "svc2", 1), "svc2/main.go": goMain, "svc2/gen/doc.go": "package gen\n",
			},
			// the placed file is what the printed line passes, so svc's own config is read no more
			asked: func(t *testing.T, dir string, env map[string]string) {
				t.Helper()
				svc := filepath.Join(dir, "svc")
				put(t, svc, map[string]string{".gragas/presets/golangci-lint/project.yml": read(t, svc, ".golangci.yml")})
				ends(t, "preset in svc", run(t, svc, env, "preset", "--apply"), 0, "done")
				if err := os.Remove(filepath.Join(svc, ".golangci.yml")); err != nil {
					t.Fatal(err)
				}
			},
			silent: []broken{
				{tool: "golangci-lint", at: "svc", file: "gen/drop.go", text: "package gen\n\nimport \"os\"\n\nfunc drop() { os.Remove(\"x\") }\n"},
			},
			found: []broken{
				{tool: "golangci-lint", at: "svc2", file: "gen/drop.go", text: "package gen\n\nimport \"os\"\n\nfunc drop() { os.Remove(\"x\") }\n", says: "errcheck"},
			},
		},
		{
			name:     "a Go project and a TypeScript project",
			projects: []string{"api", "web"},
			files: map[string]string{
				"api/go.mod": goMod, "api/main.go": goMain,
				"web/package.json": manifest, "web/tsconfig.json": strictTS, "web/src/one.ts": tsMain,
			},
			found: []broken{
				{tool: "golangci-lint", at: "api", file: "drop.go", text: unchecks, says: "errcheck"},
				{tool: "tsc", at: "web", file: "src/two.ts", text: tsBreak, says: "TS2322"},
			},
			silent: []broken{
				{tool: "golangci-lint", at: "api", file: "../web/drop.go", text: unchecks},
				{tool: "tsc", at: "web", file: "../api/two.ts", text: tsBreak},
			},
		},
		{
			name:     "packages below the root's .gragas",
			projects: []string{"."},
			files: map[string]string{
				"package.json": manifest, "tsconfig.json": `{"compilerOptions":{"strict":true},"include":["one.ts"]}` + "\n", "one.ts": tsMain,
				"web/package.json": manifest, "web/tsconfig.json": strictTS, "web/src/one.ts": tsMain,
				"lib/package.json": manifest, "lib/src/one.ts": tsMain,
			},
			steps: []string{"golangci-lint run --config .gragas/presets/golangci-lint/.golangci.yml"},
			asked: func(t *testing.T, dir string, _ map[string]string) {
				t.Helper()
				put(t, dir, map[string]string{"web/.gragas/manifest.json": `{"format":1,"kinds":[],"parts":["go"]}` + "\n"})
			},
			weaker: []broken{
				{tool: "tsc", at: ".", file: "web/tsconfig.json", text: `{"compilerOptions":{"strict":false},"include":["src"]}` + "\n"},
			},
			unheld: []broken{{tool: "tsc", at: ".", file: "lib", says: "no config of tsc was found for lib"}},
		},
	}
}

// names says whether out, what a tool printed from the folder of b, holds b's
// finding at b's file: by the path from that folder or from the repository's
// root, and never with the folder twice.
func names(out string, b broken) bool {
	out = strings.ReplaceAll(out, `\`, "/")
	if b.at != "." && strings.Contains(out, b.at+"/"+b.at+"/") {
		return false
	}
	return strings.Contains(out, b.says) && strings.Contains(out, b.file)
}

// TestPlacedNames. Risk: a tool that names a wrong path reads as one that found the break.
func TestPlacedNames(t *testing.T) {
	t.Parallel()
	b := broken{at: "svc", file: "src/two.ts", says: "TS2322"}
	for name, c := range map[string]struct {
		out  string
		want bool
	}{
		"from the folder":  {"src/two.ts(1,14): error TS2322", true},
		"from the root":    {"svc/src/two.ts:1:14 TS2322", true},
		"the folder twice": {"svc/svc/src/two.ts:1:14 TS2322", false},
		"another file":     {"src/one.ts: TS2322", false},
		"another rule":     {"src/two.ts: TS6133", false},
	} {
		if got := names(c.out, b); got != c.want {
			t.Errorf("%s: names(%q) = %v, want %v", name, c.out, got, c.want)
		}
	}
}

// TestPlacedSceneFolders. Risk: a case planted in a folder that no line was printed
// for, so nothing runs it and it reads as held.
func TestPlacedSceneFolders(t *testing.T) {
	t.Parallel()
	for _, s := range scenes() {
		for _, b := range slices.Concat(s.found, s.silent, s.weaker, s.unheld) {
			if !slices.Contains(s.projects, b.at) {
				t.Errorf("%s: %s runs in %s, which is none of %v", s.name, b.file, b.at, s.projects)
			}
		}
	}
}
