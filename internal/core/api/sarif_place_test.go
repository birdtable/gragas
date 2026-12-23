package coreapi_test

import (
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// sarifPlaces is the files of doc's results, in the order they are written.
func sarifPlaces(t *testing.T, doc []byte) []string {
	t.Helper()
	results, _ := sarifResults(t, doc)
	var out []string
	for _, r := range results {
		file, _, _ := where(r)
		out = append(out, file)
	}
	return out
}

// TestAListedNameIsHiddenInAPlaceBeforeItIsEncoded: a listed name that a
// place's encoding changes, one with a space or a letter outside ASCII, is
// hidden in it, and what stands for it is encoded as the rest is.
//
// Risk: the list is held to the encoded text alone, where hiding the name takes
// the whole place, or leaves it. Planted: ProjectSARIF handed p.Findings.
func TestAListedNameIsHiddenInAPlaceBeforeItIsEncoded(t *testing.T) {
	t.Parallel()
	for listed, file := range map[string]string{
		"zorb quux":      "z/zorb quux/a b.yaml",
		"zorb\u00e9quux": "z/zorb\u00e9quux/a b.yaml",
	} {
		names, err := format.ParseNames([]byte(listed + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := coreapi.ProjectSARIF(model.ProjectCheck{Names: names, Findings: []model.GateFinding{{Kind: model.GateExemption, File: file, Msg: "m"}}}, "v1.0.0")
		if err != nil {
			t.Fatal(err)
		}
		if got, want := sarifPlaces(t, doc), []string{"z/%3Cname%3E/a%20b.yaml"}; !slices.Equal(got, want) {
			t.Errorf("listed %q: the place is %q, want %q", listed, got, want)
		}
	}
}

// TestAPlacesEncodingMovesNoFinding: the results stand in the order the check
// gave its findings, by their own paths, and the findings keep those paths, so
// what is counted, sorted or compared by a path is as it was.
//
// Risk: a finding is another one once its place is written another way: "a b"
// comes before "a!b" and "a%20b" after it. Planted: the findings' own File
// encoded, and the results sorted by it.
func TestAPlacesEncodingMovesNoFinding(t *testing.T) {
	t.Parallel()
	files := []string{"a b.go", "a!b.go", "a%20b.go", "a[1].go"}
	if !slices.IsSorted(files) {
		t.Fatal("the files are not in their own order")
	}
	want := []string{"a%20b.go", "a!b.go", "a%2520b.go", "a%5B1%5D.go"}
	var found []model.GateFinding
	var read []model.Finding
	for _, f := range files {
		found = append(found, model.GateFinding{Kind: model.GateExemption, File: f, Entity: f, Msg: "m"})
		read = append(read, model.Finding{File: f, Entity: f, Msg: "m"})
	}
	p := model.ProjectCheck{Findings: slices.Clone(found)}
	b := model.RulebookCheck{Gate: slices.Clone(found)}
	v := model.Validation{Findings: slices.Clone(read)}
	for name, write := range map[string]func() ([]byte, error){
		"check in a project":  func() ([]byte, error) { return coreapi.ProjectSARIF(p, "v1.0.0") },
		"check in a rulebook": func() ([]byte, error) { return coreapi.CheckSARIF(b, "v1.0.0") },
		"validate":            func() ([]byte, error) { return coreapi.ValidationSARIF(v, "v1.0.0") },
	} {
		doc, err := write()
		if err != nil {
			t.Fatal(err)
		}
		if got := sarifPlaces(t, doc); !slices.Equal(got, want) {
			t.Errorf("%s: the places are %q, want %q", name, got, want)
		}
	}
	if !reflect.DeepEqual(p.Findings, found) || !reflect.DeepEqual(b.Gate, found) || !reflect.DeepEqual(v.Findings, read) {
		t.Errorf("the findings changed: %+v, %+v, %+v", p.Findings, b.Gate, v.Findings)
	}
}

// TestContractSARIFSaysNoLoginAndNoFolderOfADrive: a document typed by an
// address keeps the words that stand for it as its place, and one typed at a
// drive outside the project is its last name alone.
//
// Risk: a word that is not shown elsewhere is said in the report, or its last
// part is. Planted: documentPlace with no ShownWord.
func TestContractSARIFSaysNoLoginAndNoFolderOfADrive(t *testing.T) {
	t.Parallel()
	got := model.ContractCheck{Findings: []model.Finding{{Msg: "m"}}}
	typed, err := os.ReadFile(path.Join("testdata", "sarif-typed-places.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// each row is what is typed, a tab and the place; no place is the words
	// shown for what is typed, encoded
	for row := range strings.Lines(string(typed)) {
		file, want, ok := strings.Cut(strings.TrimRight(row, "\r\n"), "\t")
		if !ok {
			t.Fatalf("no tab in %q", row)
		}
		if want == "" {
			want = uriEscaped(coreapi.ShownWord(file))
		}
		w := porttest.NewWorld(t)
		w.Seed(".", nil)
		w.Seed(path.Dir(file), map[string]string{path.Base(file): "{}"})
		doc, err := coreapi.ContractSARIF(w.Ports(), got, file, "", "v1.0.0")
		if err != nil {
			t.Fatal(err)
		}
		if at := sarifPlaces(t, doc); !slices.Equal(at, []string{want}) {
			t.Errorf("%s: the place is %q, want %q", file, at, want)
		}
		if strings.Contains(string(doc), "hunter2") || strings.Contains(string(doc), "someone") {
			t.Errorf("the document says a login or a folder: %s", doc)
		}
	}
}

// TestContractSARIFSaysNoLoginOfTheFolderItRunsIn: a document in a folder
// whose name holds a login is its last name alone, typed as a plain name there or
// as the whole path from the root of the project.
//
// Risk: the typed word is judged and its place in the repository is not, or the
// place and not the word. Planted: documentPlace judging the typed word alone.
func TestContractSARIFSaysNoLoginOfTheFolderItRunsIn(t *testing.T) {
	t.Parallel()
	const repo = "/repo"
	w := porttest.NewWorld(t)
	w.Seed(repo, map[string]string{".git": ""})
	for name, below := range map[string]string{
		"with a scheme": "docs/https:/user:hunter2@host.example",
		"with none":     "docs/someone:hunter2@host.example",
	} {
		w.Seed(repo+"/"+below, map[string]string{"a.json": "{}"})
		for typed, in := range map[string]string{"a.json": repo + "/" + below, below + "/a.json": repo} {
			p := w.Ports()
			p.Tree = runsIn{p.Tree, in}
			doc, err := coreapi.ContractSARIF(p, model.ContractCheck{Findings: []model.Finding{{Msg: "m"}}}, typed, "", "v1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			if at := sarifPlaces(t, doc); !slices.Equal(at, []string{"a.json"}) {
				t.Errorf("%s: %s typed in %s has the place %q, want the last name alone", name, typed, in, at)
			}
		}
	}
}

// TestAWholeContractSARIFDocumentIsAsItsFileHoldsIt: a document with a place
// that needs encoding is the one testdata holds, which the standard's schema
// reads (internal/host/jsonschema, sarifReports).
//
// Risk: what contract validate --sarif writes is held to our own schema alone.
func TestAWholeContractSARIFDocumentIsAsItsFileHoldsIt(t *testing.T) {
	t.Parallel()
	const repo, file = "/repo", "/repo/docs/a b[1].json"
	w := porttest.NewWorld(t)
	w.Seed(repo, map[string]string{".git": ""})
	w.Seed(path.Dir(file), map[string]string{path.Base(file): "{}"})
	p := w.Ports()
	p.Tree = runsIn{p.Tree, repo}
	got := model.ContractCheck{Findings: []model.Finding{{Entity: "bundle", Msg: "the document holds a member its schema does not name"}}}
	doc, err := coreapi.ContractSARIF(p, got, file, "", "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(path.Join("testdata", "contract.sarif.json"))
	if err != nil || string(doc) != string(want) {
		t.Errorf("testdata/contract.sarif.json (%v) does not hold the document:\n%s", err, doc)
	}
}

// runsIn is a tree whose working folder is folder, and which places a file with
// a colon in its path, as a system does that allows one.
type runsIn struct {
	port.Tree
	folder string
}

func (r runsIn) Open(dir string) (model.Root, error) {
	if !strings.HasPrefix(dir, "/") {
		dir = path.Join(r.folder, dir)
	}
	return r.Tree.Open(dir)
}

func (r runsIn) Within(root model.Root, abs string) (string, error) {
	rel, ok := strings.CutPrefix(abs, string(root)+"/")
	if !ok {
		return "", port.ErrOutside
	}
	return rel, nil
}

// uriEscaped is words with what this file's rows hold percent-encoded.
func uriEscaped(words string) string {
	return strings.NewReplacer(" ", "%20", ":", "%3A").Replace(words)
}
