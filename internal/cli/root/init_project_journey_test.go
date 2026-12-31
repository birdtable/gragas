package root

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// servedTools is the five served tools as the journey's release ships them,
// read from beside the recorded answers, outside the command tree.
type servedTools struct {
	Tools []struct {
		Tool, Wiring string
		// Own is the build's member that names the project's own file, which a
		// tool that does not extend has
		Own string
		// Answer names the case the served plugin records; a tool with none
		// is Answered here
		Answer, Answered string
		Names, Requires  []string
	}
	Presets map[string]string
	// Configs is the text around the printed lines of each config, in order
	Configs map[string][]string
}

func served(t *testing.T) servedTools {
	t.Helper()
	var s servedTools
	if err := json.Unmarshal([]byte(readFile(t, "../../core/api/testdata/journey/five-tools.json")), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// TestTheJourneyOfAProjectWithTheFiveServedToolsEndsDone: what a person does
// and nothing else. Init is planned, then applied in an empty project; each
// line it printed is put in the config it names, as printed; check ends done.
// It ends the same with the release's npm package installed as without it, and
// without it says nothing of an installed build.
func TestTheJourneyOfAProjectWithTheFiveServedToolsEndsDone(t *testing.T) {
	t.Parallel()
	five := served(t)
	ship := maps.Clone(five.Presets)
	for _, s := range five.Tools {
		mod := "\x00asm\x01\x00\x00\x00" + s.Tool
		names := `["` + strings.Join(s.Names, `", "`) + `"]`
		var requires []string
		for _, r := range s.Requires {
			requires = append(requires, `{"name": "`+r+`", "versions": ">=1.0.0 <100.0.0"}`)
		}
		ship["plugins/"+s.Tool+"/1.0.0/plugin.json"] = `{"contract": 4, "needs": [], "kind": "tool", "name": "` + s.Tool + `", "version": "1.0.0", "tool": "` + s.Tool +
			`", "tool_versions": ">=1.0.0 <2.0.0", "targets": ["source"], "provides": ["entries", "build"], ` + s.Wiring + `, "warning": false, "build": {"names": ` + names +
			`, "inputs": [], "mark": false` + s.Own + `, "requires": [` + strings.Join(requires, ",") + `]}, "programs": [{"id": "` + s.Tool + `", "path": "bin/` + s.Tool +
			`", "version_argv": ["--version"], "versions": ">=1.0.0 <2.0.0"}], "wasm": "` + digest.Prefixed([]byte(mod)) + "\"}\n"
		ship["plugins/"+s.Tool+"/1.0.0/plugin.wasm"] = mod
	}
	for name, installed := range map[string]bool{"with no package installed": false, "with the release's package installed": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := releasedInit(t, maps.Clone(ship), "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base")
			w := j.sc.out
			// one package below, so that a file of each package is asked for
			pkg := map[string]string{"apps/web/.gragas/manifest.json": "{\"format\":1,\"parts\":[\"base\"]}\n"}
			// the in-memory world's mark of a repository, which a person's git init makes
			files := maps.Clone(pkg)
			files[".git"] = "gitdir: elsewhere\n"
			w.Seed(".", files)
			// check opens a folder of the machine's own
			w.Seed(filepath.FromSlash("/"), map[string]string{})
			w.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}, Index: pkg, Bases: noBaseRef()})
			for _, s := range five.Tools {
				answer := s.Answered
				if s.Answer != "" {
					// the answer the served plugin's case records, kept beside
					// the core's own test of it
					answer = readFile(t, "../../core/api/testdata/recorded/"+s.Answer+".json")
				}
				err := w.InstallRecorded(j.root, []byte(ship["plugins/"+s.Tool+"/1.0.0/plugin.json"]),
					[]byte(ship["plugins/"+s.Tool+"/1.0.0/plugin.wasm"]), []byte(answer))
				if err != nil {
					t.Fatalf("%s: %v", s.Tool, err)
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
			before, listed := len(j.sc.out.Said), len(sayOf(j))
			if code := j.run(); code != 0 {
				t.Fatalf("init --apply: exit %d\n%s", code, j.told())
			}
			applied := strings.Join(j.sc.out.Said[before:], "\n") + sayOf(j)[listed:]
			for _, line := range printedLine.FindAllString(plan, -1) {
				if !strings.Contains(applied, line) {
					t.Errorf("init --apply does not say %q", line)
				}
			}
			addPrintedLines(t, j, five.Configs, plan)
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
var printedLine = regexp.MustCompile(`(?m)^ +import \S+ +(.+)\n +goes in (?:a line among the imports at the top of|an entry of the list at \S+ in|an entry of the list|the value at \S+ in) (\S+?)(?: exports)?, which`)

// addPrintedLines writes each config the run named, holding every line it
// printed for it exactly as printed, in the form the run said it goes in. It
// fails unless the lines are those of the five tools.
func addPrintedLines(t *testing.T, j *journalProcess, configs map[string][]string, said string) {
	t.Helper()
	got := map[string][]string{}
	for _, m := range printedLine.FindAllStringSubmatch(said, -1) {
		if !slices.Contains(got[m[2]], m[1]) {
			got[m[2]] = append(got[m[2]], m[1])
		}
	}
	files := map[string]string{}
	for file, lines := range got {
		around := configs[file]
		if len(around) != len(lines)+1 {
			continue
		}
		text := around[0]
		for i, line := range lines {
			text += line + around[i+1]
		}
		files[file] = text
	}
	// got, not files: a line in a sixth file is skipped above
	if have, want := slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(configs)); !slices.Equal(have, want) || len(files) != len(want) {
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
