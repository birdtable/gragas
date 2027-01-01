package proof_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// modules are the outside modules the listed sources import, and why a new
// version of each could change a verdict. Their go.mod lines are in the digest.
func modules() []struct{ path, why string } {
	return []struct{ path, why string }{
		{"github.com/tetratelabs/wazero", "the wasm runtime a plugin runs in"},
		{"github.com/birdtable/go-proc", "the sandbox and the process runner a tool runs under"},
		{"github.com/birdtable/go-files", "confines and trusts the files a run reaches"},
		{"github.com/birdtable/go-shell", "reads how a tool's command line is written"},
		{"github.com/birdtable/go-run", "the codes and words a held run is read by"},
		{"github.com/bmatcuk/doublestar/v4", "matches the paths a step takes"},
		{"go.yaml.in/yaml/v3", "reads a document for its strict parse"},
		{"github.com/Masterminds/semver/v3", "holds a tool's version to a step's range"},
		{"golang.org/x/mod", "orders versions"},
	}
}

// judgedAs is Judging and the digest of the files it was last answered for.
const judgedAs = "judging-17 ba4e522e129536cb6c9eb547975921cdabba8685c3cb89c73496b123c58c47e8"

// TestAChangeToHowAVerdictIsJudgedIsAnswered holds Judging to the sources that
// decide a verdict. A forgotten raise would read an old cell as current, so
// each change to them is answered here. Risk: a proof made by other judging
// read as today's.
func TestAChangeToHowAVerdictIsJudgedIsAnswered(t *testing.T) {
	t.Parallel()
	h := digest.New()
	for _, j := range judged() {
		files := []string{j.path}
		if path.Ext(j.path) == "" {
			entries, err := os.ReadDir(path.Join("../..", j.path))
			if err != nil {
				t.Fatal(err)
			}
			files = files[:0]
			for _, e := range entries {
				name := e.Name()
				if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") && path.Join(j.path, name) != "core/proof/judging.go" {
					files = append(files, path.Join(j.path, name))
				}
			}
		}
		for _, file := range files {
			data, err := os.ReadFile(path.Join("../..", file))
			if err != nil {
				t.Fatal(err)
			}
			text := strings.ReplaceAll(string(data), "\r\n", "\n")
			fmt.Fprintf(h, "%s %d\n%s", file, len(text), text)
			if strings.HasSuffix(file, ".go") {
				unlisted(t, file, data)
			}
		}
	}
	mod, err := os.ReadFile("../../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range modules() {
		var line string
		for l := range strings.Lines(string(mod)) {
			if f := strings.Fields(l); len(f) > 1 && f[0] == m.path {
				line = f[0] + " " + f[1]
			}
		}
		if line == "" {
			t.Fatalf("go.mod requires no %s, listed as: %s", m.path, m.why)
		}
		fmt.Fprintf(h, "%s\n", line)
	}
	if got := proof.Judging + " " + digest.HexOf(h); got != judgedAs {
		t.Errorf("how a verdict is judged changed. Raise proof.Judging if a verdict could change, else write the new digest down: judgedAs = %q", got)
	}
}

// TestEveryReaderOfARecordedRunIsJudged holds judged to the files that read a
// recorded run, and to those of check that are named for one. Risk: a reader the digest leaves out reads a run another way,
// and nobody is asked whether Judging is raised.
func TestEveryReaderOfARecordedRunIsJudged(t *testing.T) {
	t.Parallel()
	// each function of core/proof that reads a run or holds one to its judge
	readers := []string{"ReadRecordedRun", "OpenRecordedRuns", "openRecordedRuns", "HoldRecorded"}
	listed := func(file string) bool {
		return slices.ContainsFunc(judged(), func(j struct{ path, why string }) bool { return j.path == file || j.path == path.Dir(file) })
	}
	seen := map[string]bool{}
	for _, root := range []string{"../..", "../../../cmd"} {
		for _, e := range repotest.List(t, root, "") {
			at := filepath.Join(root, filepath.FromSlash(e.Path))
			if e.Dir || !strings.HasSuffix(at, ".go") || strings.HasSuffix(at, "_test.go") || strings.Contains(at, "testdata") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), at, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			file := strings.TrimPrefix(filepath.ToSlash(at), "../../")
			reads := strings.HasPrefix(file, "core/api/check_project_recorded")
			ast.Inspect(f, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && slices.Contains(readers, id.Name) {
					seen[id.Name], reads = true, true
				}
				return true
			})
			if reads && !listed(file) {
				t.Errorf("%s reads a recorded run: list it in judged, with why", file)
			}
		}
	}
	for _, name := range readers {
		if !seen[name] {
			t.Errorf("no source names %s: write what reads a run now", name)
		}
	}
}

// judged is what decides a verdict, below internal/, and why each is listed. A
// name with no extension is a folder: every Go file directly in it that is no
// test. None of these has a subfolder but testdata, and one that decides something is listed by name.
func judged() []struct{ path, why string } {
	return []struct{ path, why string }{
		{"core/proof", "places the cases, reads what a run found of them and gives the cell its word"},
		{"core/plugins", "reads back what a plugin answers and turns it into findings"},
		{"core/wire", "decodes every plugin answer a verdict is read from"},
		{"host/plugin", "calls the plugin and reads its answer"},
		{"model/plugin", "the plugin's contract: what an answer is read as"},
		{"host/sandbox", "decides what a tool can reach while it judges"},
		{"host/tool", "runs the tool and reads its output and exit"},
		{"core/api/prove_jobs.go", "builds the jobs: what is proven, at which level and with which files"},
		{"core/api/prove_read.go", "runs one side of a job and reads what the tool found"},
		{"core/api/prove_recorded.go", "gives a recorded run's judge the line of its example"},
		{"core/api/check_project_recorded.go", "says what a project's row holds for its judge"},
		{"core/api/check_project_recorded_base.go", "holds the rows to those of the base"},
		{"core/api/check_project_recorded_judge.go", "reads a project's recorded runs and holds them to their judge"},
		{"core/api/check_project_recorded_release.go", "says which rules of a release ask for a run"},
		{"core/api/check_project_recorded_say.go", "says what a judge answered of a run"},
		{"core/api/check_project_recorded_unfilled.go", "says why no run was held to a row"},
		{"core/api/recorded_files.go", "reads the files that line's judge needs: lists and manifests"},
		{"core/project/files.go", "reads that line strictly"},
		{"core/project/held_checks.go", "says which rows it holds"},
		{"core/project/held_line.go", "says what is no plain command"},
		{"core/project/held_recorded.go", "holds what a row says for its judge"},
		{"host/assets/runs/steps.json", "the command lines a run's steps are held to, and which bits of a mode let others write a file"},
		{"core/api/prove_switched.go", "writes the config with an option off, which no cell is keyed by"},
		{"pathglob", "picks the files a step takes"},
		{"host/trust", "says which files and folders a run may use"},
		{"pluginbundle", "judges a bundle and what its plugin is granted"},
		{"canon", "decodes and encodes the documents a verdict is read from"},
		{"ordered", "reads a document strictly and points into it"},
		{"exit", "the words and codes a held run and a probe are read by"},
		{"model/held_recorded.go", "the queries a schema is read by"},
		{"model/proof.go", "the levels and reasons of a proof"},
		{"model/standing.go", "the truths a cell can have"},
		{"model/samename.go", "when two names are one"},
		{"model/unshown.go", "which runes of an answer are refused"},
		{"model/versionrange.go", "whether a tool's version is in a range, and which is newer"},
	}
}

// excused are the packages of gragas's own that the listed sources import and
// the digest leaves out, and why a change there needs no answer here.
func excused() []struct{ path, why string } {
	return []struct{ path, why string }{
		{"model", "shared types; the files of it that work something out for a verdict are listed by name"},
		{"port", "the ports and their errors; what answers one for a verdict is listed"},
		{"digest", "SHA-256: a change moves every key, which ages the cells by itself"},
		{"core/format", "reads the book, whose bytes move a cell's key"},
		{"core/project", "the project's own files; the ones that read an example's line are listed by name"},
		{"core/link", "writes the presets, which every cell is keyed by the bytes of, but for the one with an option off"},
		{"watch", "runs the compile of modules beside the calls and ends it: when a module is compiled, never what one answers"},
	}
}

// unlisted fails over an import of file that nothing answers for: a package of
// gragas's own neither listed nor excused, or a module modules does not name.
func unlisted(t *testing.T, file string, data []byte) {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), file, data, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range f.Imports {
		p := strings.Trim(spec.Path.Value, `"`)
		if inside, own := strings.CutPrefix(p, "github.com/birdtable/gragas/internal/"); own {
			named := func(e struct{ path, why string }) bool { return e.path == inside }
			if !slices.ContainsFunc(judged(), named) && !slices.ContainsFunc(excused(), named) {
				t.Errorf("%s imports internal/%s: list it in judged or excuse it, with why", file, inside)
			}
			continue
		}
		if host, _, _ := strings.Cut(p, "/"); !strings.Contains(host, ".") {
			continue
		}
		if !slices.ContainsFunc(modules(), func(m struct{ path, why string }) bool { return strings.HasPrefix(p+"/", m.path+"/") }) {
			t.Errorf("%s imports %s: name its module in modules, with why", file, p)
		}
	}
}
