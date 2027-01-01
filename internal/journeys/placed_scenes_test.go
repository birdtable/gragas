package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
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
// each folder of projects has been followed and check there has ended as ends says.
type scene struct {
	name     string
	files    map[string]string
	projects []string
	// steps are command lines a CI step at the root takes because check's own row prints them: init prints no CI
	// line for a Go tool in a folder with no go.mod.
	steps []string
	// asked does the rest of what check's rows ask of a person before it ends 0.
	asked func(t *testing.T, dir string, env map[string]string)
	// finds is, by project, how the one finding begins that check there ends 1 on; check ends 0 everywhere else.
	finds map[string]string
	// ends is what check ends on after the printed lines, and says is what it
	// then says, beside unheld.
	ends int
	says []string
	// found are planted after check has ended; each tool names its file.
	found []broken
	// logged are planted with them: what the tool's line says of the file is
	// logged, and nothing is asked of it.
	logged []broken
	// silent are planted with them: no tool run from its folder names the file.
	silent []broken
	// below is asked once check has ended, of a project called from below too.
	below func(t *testing.T, dir string, env map[string]string)
	// weaker are lines added one at a time; check in its folder then ends 1 and
	// a finding names the file. Where ends is 4 it ends 4, with a finding that
	// holds says and was not there before the line.
	weaker []broken
	// unheld are folders check names a not-checked row for and never counts as held.
	unheld []broken
	// unfollowed are the files whose printed line of tsc is left out, as for a
	// package that was added after init.
	unfollowed []string
}

const (
	goMod    = "module example.invalid/svc\n\ngo 1.25\n"
	goMain   = "package main\n\nfunc main() {}\n"
	unchecks = "package main\n\nimport \"os\"\n\nfunc drop() { os.Remove(\"x\") }\n"
	tsMain   = "export const one = 1;\n"
	tsBreak  = "export const two: number = \"two\";\n"
	noLang   = "# Title\n\n```\ncode\n```\n"
	manifest = `{"name":"example","private":true}` + "\n"
	goStep   = "golangci-lint run --config .gragas/presets/golangci-lint/.golangci.yml"
	strictTS = `{"compilerOptions":{"strict":true},"include":["src"]}` + "\n"
)

// weakerWeb turns web's strict off.
func weakerWeb() broken {
	return broken{tool: "tsc", at: ".", file: "web/tsconfig.json", text: `{"compilerOptions":{"strict":false},"include":["src"]}` + "\n",
		says: "web/tsconfig.json go.errors.2 (tsc strict)"}
}

// below is the files of a repository whose root has a .gragas and two packages
// below it, web with a config of tsc and lib without, with root's added.
func below(root map[string]string) map[string]string {
	const own = `{"format":1,"kinds":[],"parts":["go"]}` + "\n"
	files := map[string]string{
		"package.json":     manifest,
		"web/package.json": manifest, "web/.gragas/manifest.json": own, "web/tsconfig.json": strictTS, "web/src/one.ts": tsMain,
		"lib/package.json": manifest, "lib/.gragas/manifest.json": own, "lib/src/one.ts": tsMain,
	}
	maps.Copy(files, root)
	return files
}

// notWhole is what check says over a root config that names its files: it is
// not read whole, and nothing is found.
func notWhole() []string {
	return []string{"a setting was not read whole, in tsconfig.json at files", "not judged for go.errors.2", "; 0 findings,"}
}

func scenes() []scene {
	return []scene{
		{
			name:     "one project in svc",
			projects: []string{"svc"},
			below:    sameFromBelow,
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
			// the placed file is what the printed line passes, so svc's own config is read no more. Its rows count from
			// the repository's root, and a path left out takes every linter off it, which is a weaker line
			asked: func(t *testing.T, dir string, env map[string]string) {
				t.Helper()
				svc := filepath.Join(dir, "svc")
				own := strings.Replace(read(t, svc, ".golangci.yml"), "^gen/", "^svc/gen/", 1)
				put(t, svc, map[string]string{".gragas/presets/golangci-lint/project.yml": own})
				ends(t, "preset in svc", run(t, svc, env, "preset", "--apply"), 0, "done")
				if err := confine.Remove(configtest.Root(t, svc), ".golangci.yml"); err != nil {
					t.Fatal(err)
				}
			},
			finds: map[string]string{"svc": "svc/.gragas/presets/golangci-lint/project.yml:5: golangci-lint "},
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
		// A must rule stands on a config that is missing or not read whole in this
		// scene and the two after it, so check ends 4 there and not 0: it does not
		// count what it could not read as held.
		{
			name:     "a package without a config below the root's .gragas",
			projects: []string{"."},
			files:    below(nil),
			ends:     4,
			says:     []string{"there is no tsconfig.json", "not judged: go.errors.2"},
			steps:    []string{goStep},
			weaker:   []broken{weakerWeb()},
			// no line adds lib's config, nor one at the root that would take lib in
			unfollowed: []string{"tsconfig.json", "lib/tsconfig.json"},
			unheld:     []broken{{tool: "tsc", at: ".", file: "lib", says: "no config of tsc was found for lib"}},
		},
		{
			name:       "a root config that names its files over a package without one",
			projects:   []string{"."},
			files:      below(map[string]string{"tsconfig.json": `{"compilerOptions":{"strict":true},"files":["one.ts"]}` + "\n", "one.ts": tsMain}),
			ends:       4,
			says:       notWhole(),
			steps:      []string{goStep},
			weaker:     []broken{weakerWeb()},
			unfollowed: []string{"lib/tsconfig.json"},
			unheld:     []broken{{tool: "tsc", at: ".", file: "lib", says: "a setting was not read whole, in tsconfig.json at files"}},
		},
		{
			name:     "a root config that names its files over packages no command runs tsc on",
			projects: []string{"."},
			files:    below(map[string]string{"tsconfig.json": `{"compilerOptions":{"strict":true},"files":["one.ts"]}` + "\n", "one.ts": tsMain}),
			ends:     4,
			says:     notWhole(),
			steps:    []string{goStep},
			weaker:   []broken{weakerWeb()},
			unheld: []broken{
				{tool: "tsc", at: ".", file: "web", says: "no command was found that runs tsc on web/tsconfig.json"},
				{tool: "tsc", at: ".", file: "lib", says: "no command was found that runs tsc on lib/tsconfig.json"},
			},
		},
		{
			name:     "a Go module below the root's",
			projects: []string{"."},
			files: map[string]string{
				"go.mod": goMod, "main.go": goMain,
				"sub/go.mod": strings.Replace(goMod, "svc", "sub", 1), "sub/main.go": goMain,
			},
			unheld: []broken{{tool: "golangci-lint", at: ".", file: "sub", says: "no command was found that runs golangci-lint in sub"}},
			logged: []broken{{tool: "golangci-lint", at: ".", file: "sub/drop.go", text: unchecks}},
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
		for _, b := range slices.Concat(s.found, s.logged, s.silent, s.weaker, s.unheld) {
			if !slices.Contains(s.projects, b.at) {
				t.Errorf("%s: %s runs in %s, which is none of %v", s.name, b.file, b.at, s.projects)
			}
		}
	}
}

// TestPlacedSceneEnds. Risk: a scene that ends 4 and asks for no words takes any
// failure of check for the one it means.
func TestPlacedSceneEnds(t *testing.T) {
	t.Parallel()
	for _, s := range scenes() {
		if s.ends == 0 {
			continue
		}
		if len(s.says) == 0 {
			t.Errorf("%s: check ends %d and no words of it are asked for", s.name, s.ends)
		}
		for _, b := range s.weaker {
			if b.says == "" {
				t.Errorf("%s: no finding is asked for over a weaker %s", s.name, b.file)
			}
		}
	}
}

// TestPlacedGoModule. Risk: a project in a go module is let off its run line.
func TestPlacedGoModule(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	for _, d := range []string{"api/cmd", "web"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	write(t, dir, "api/go.mod", goMod)
	for p, want := range map[string]bool{".": false, "web": false, "api": true, "api/cmd": true} {
		if got := goModule(dir, p); got != want {
			t.Errorf("goModule(%s) = %v, want %v", p, got, want)
		}
	}
}
