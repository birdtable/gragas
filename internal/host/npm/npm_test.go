package npm_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/npm"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// over is one byte past what a package.json is read to.
const over = 8<<20 + 1

const pkgText = `{"name":"x","dependencies":{"zod":"^3.0.0","react":"18.2.0"},"devDependencies":{"vitest":"~2.1.0","react":"^17"}}`

func read(t *testing.T, data string) ([]model.Dependency, error) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("/work/a", map[string]string{"package.json": data})
	return npm.Reader{Tree: w.Ports().Tree}.Read(root, "package.json")
}

func TestReaderAnswersTheDependenciesContract(t *testing.T) {
	t.Parallel()
	contracttest.Dependencies(t, func(t *testing.T) contracttest.DependenciesSetup {
		t.Helper()
		w := porttest.NewWorld(t)
		return contracttest.DependenciesSetup{
			D:    npm.Reader{Tree: w.Ports().Tree},
			Root: w.Seed("/work/a", map[string]string{"package.json": pkgText, "go.mod": "module x\n\nrequire example.com/a v1.0.0\n"}),
			Path: "package.json", Other: "go.mod",
			Want: []model.Dependency{
				{Name: "react", Version: "18.2.0", Ecosystem: model.EcosystemNode},
				{Name: "zod", Version: "^3.0.0", Ecosystem: model.EcosystemNode},
				{Name: "vitest", Version: "~2.1.0", Ecosystem: model.EcosystemNode},
			},
			Empty: w.Seed("/work/b", nil),
			Data:  []byte(pkgText),
			Requires: model.DependencyManifest{Name: "x", Ecosystem: model.EcosystemNode, Requires: []model.Requirement{
				{Name: "react", From: model.FromRegistry}, {Name: "vitest", From: model.FromRegistry}, {Name: "zod", From: model.FromRegistry},
			}},
			Unread: []byte(`{"dependencies":{"a":{"` + contracttest.Hidden + `":1}}}`),
		}
	})
}

func TestReaderWithNoTablesHasNoRows(t *testing.T) {
	t.Parallel()
	if rows, err := read(t, `{"name":"x"}`); err != nil || len(rows) != 0 {
		t.Errorf("rows %v error %v", rows, err)
	}
}

func TestReaderRefusesWhatIsNotAPackageJSON(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"not json":                   "{not json",
		"empty":                      "",
		"not an object":              "[1,2]",
		"a table that is a list":     `{"dependencies":["a"]}`,
		"a version that is a number": `{"dependencies":{"a":1}}`,
	} {
		rows, err := read(t, data)
		if err == nil || len(rows) != 0 || !strings.Contains(err.Error(), "package.json") {
			t.Errorf("%s: rows %v error %v", name, rows, err)
		}
	}
}

// boundary: maxManifest
//
// A package.json of exactly the cap is read; one byte more is refused.
func TestReaderHoldsTheCapAtItsBoundary(t *testing.T) {
	t.Parallel()
	pkg := `{"dependencies":{"a":"1"}}`
	rows, err := read(t, pkg+strings.Repeat(" ", over-1-len(pkg)))
	if err != nil || len(rows) != 1 {
		t.Errorf("at the cap: rows %v error %v", rows, err)
	}
	rows, err = read(t, pkg+strings.Repeat(" ", over-len(pkg)))
	if err == nil || len(rows) != 0 {
		t.Errorf("over the cap: rows %v error %v", rows, err)
	}
}

// Each document below is read as npm reads it: only the exact key counts, and
// the last copy of a repeated key wins.
func TestReaderTakesOnlyTheExactKey(t *testing.T) {
	t.Parallel()
	rows, err := read(t, `{"Dependencies":{"evil":"1"},"DEVDEPENDENCIES":{"worse":"1"}}`)
	if err != nil || len(rows) != 0 {
		t.Errorf("rows %v error %v", rows, err)
	}
}

func TestReaderIgnoresACopyOfAKeyThatDiffersInCase(t *testing.T) {
	t.Parallel()
	rows, err := read(t, `{"dependencies":{"a":"1"},"DEPENDENCIES":{"b":"2"}}`)
	want := []model.Dependency{{Name: "a", Version: "1", Ecosystem: model.EcosystemNode}}
	if err != nil || !slices.Equal(rows, want) {
		t.Errorf("rows %v error %v, want %v", rows, err, want)
	}
}

func TestReaderTakesTheLastCopyOfARepeatedKey(t *testing.T) {
	t.Parallel()
	rows, err := read(t, `{"dependencies":{"a":"1"},"dependencies":{"b":"2"}}`)
	want := []model.Dependency{{Name: "b", Version: "2", Ecosystem: model.EcosystemNode}}
	if err != nil || !slices.Equal(rows, want) {
		t.Errorf("rows %v error %v, want %v", rows, err, want)
	}
}

// FuzzReaderAnswersRowsOrAnErrorNeverBoth: any bytes a package.json holds are
// read to rows of the Node ecosystem with a name each once, or to an error and
// no rows, and never to a panic.
func FuzzReaderAnswersRowsOrAnErrorNeverBoth(f *testing.F) {
	for _, s := range []string{
		"", "{}", "[]", "null", pkgText, `{"dependencies":null}`, `{"dependencies":[]}`,
		`{"dependencies":{"a":1}}`, `{"dependencies":{"a":"1"},"dependencies":{"b":"2"}}`,
		`{"Dependencies":{"a":"1"}}`, `{"devDependencies":{"a":"1"},"dependencies":{"a":"2"}}`,
		"\x00\xff{", `{"dependencies":{"":""}}`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, data string) {
		rows, err := read(t, data)
		if err != nil {
			if rows != nil {
				t.Errorf("rows %v come with the error %v", rows, err)
			}
			return
		}
		seen := map[string]bool{}
		for _, r := range rows {
			if r.Ecosystem != model.EcosystemNode || seen[r.Name] {
				t.Errorf("row %+v is of another ecosystem or repeats a name in %v", r, rows)
			}
			seen[r.Name] = true
		}
	})
}
