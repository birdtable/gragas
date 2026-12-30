package proof_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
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
const judgedAs = "judging-13 ede487c77afe298a4d7b5e9738bc1d0bb8a2386058c99be86191ce422e51a7a7"

// TestAChangeToHowAVerdictIsJudgedIsAnswered holds Judging to the sources that
// decide a verdict. A forgotten raise would read an old cell as current, so
// each change to them is answered here. Risk: a proof made by other judging
// read as today's.
func TestAChangeToHowAVerdictIsJudgedIsAnswered(t *testing.T) {
	t.Parallel()
	h := digest.New()
	for _, j := range judged() {
		files := []string{j.path}
		if !strings.HasSuffix(j.path, ".go") {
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
			unlisted(t, file, data)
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

// judged is what decides a verdict, below internal/, and why each is listed. A
// folder is every Go file directly in it that is no test: none of these has a
// subfolder but testdata, and one that decides something is listed by name.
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
		{"core/api/prove_switched.go", "writes the config with an option off, which no cell is keyed by"},
		{"pathglob", "picks the files a step takes"},
		{"host/trust", "says which files and folders a run may use"},
		{"pluginbundle", "judges a bundle and what its plugin is granted"},
		{"canon", "decodes and encodes the documents a verdict is read from"},
		{"ordered", "reads a document strictly and points into it"},
		{"exit", "the words and codes a held run and a probe are read by"},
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
		{"core/link", "writes the presets, which every cell is keyed by the bytes of, but for the one with an option off"},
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
