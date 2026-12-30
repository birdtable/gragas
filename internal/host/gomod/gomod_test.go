package gomod_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/gomod"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// over is one byte past what a go.mod is read to.
const over = 8<<20 + 1

const modText = "module example.com/x\n\ngo 1.22\n\nrequire (\n\tgithub.com/spf13/cobra v1.10.2\n\tgolang.org/x/text v0.44.0 // indirect\n\tgithub.com/a/b v0.1.0\n)\n\nreplace github.com/a/b => ../b\n"

func read(t *testing.T, files map[string]string) ([]model.Dependency, error) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("/work/a", files)
	return gomod.Reader{Tree: w.Ports().Tree}.Read(root, "go.mod")
}

func TestReaderAnswersTheDependenciesContract(t *testing.T) {
	t.Parallel()
	contracttest.Dependencies(t, func(t *testing.T) contracttest.DependenciesSetup {
		t.Helper()
		w := porttest.NewWorld(t)
		return contracttest.DependenciesSetup{
			D:    gomod.Reader{Tree: w.Ports().Tree},
			Root: w.Seed("/work/a", map[string]string{"go.mod": modText, "package.json": `{"dependencies": {"react": "^18"}}`}),
			Path: "go.mod", Other: "package.json", Module: "example.com/x",
			Want: []model.Dependency{
				{Name: "github.com/spf13/cobra", Version: "v1.10.2", Ecosystem: model.EcosystemGo},
				{Name: "golang.org/x/text", Version: "v0.44.0", Ecosystem: model.EcosystemGo},
				{Name: "github.com/a/b", Version: "v0.1.0", Ecosystem: model.EcosystemGo, Replaced: true},
			},
			Empty: w.Seed("/work/b", nil),
			Data:  []byte(modText),
			Requires: model.DependencyManifest{Name: "example.com/x", Ecosystem: model.EcosystemGo, Requires: []model.Requirement{
				{Name: "github.com/a/b", Version: "v0.1.0", Replaced: true, From: model.FromFolder},
				{Name: "github.com/spf13/cobra", Version: "v1.10.2", From: model.FromRegistry},
				{Name: "golang.org/x/text", Version: "v0.44.0", Indirect: true, From: model.FromRegistry},
			}},
			Unread: []byte("module example.com/x\n\n" + contracttest.Hidden + " v1.0.0\n"),
		}
	})
}

func TestReaderMalformedGoModIsAnErrorAndNoRows(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"binary":     "\x00\x01\x02not a modfile",
		"open block": "module x\n\nrequire (\n\ta.b/c v1.0.0\n",
	} {
		rows, err := read(t, map[string]string{"go.mod": data})
		if err == nil || len(rows) != 0 || !strings.Contains(err.Error(), "go.mod") {
			t.Errorf("%s: rows %v error %v", name, rows, err)
		}
	}
}

// boundary: maxManifest
//
// A go.mod of exactly the cap is read; one byte more is refused.
// TestReaderRefusesARequireGoRefuses: a require whose path or version go
// refuses is an error naming the file and the require, and no rows, as the
// locate of a go tool once refused it.
func TestReaderRefusesARequireGoRefuses(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"a path with a space":   "module x\n\nrequire \"a b/c\" v1.0.0\n",
		"a path with no dot":    "module x\n\nrequire nodot v1.0.0\n",
		"a version of no major": "module x\n\nrequire a.b/c/v2 v1.0.0\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rows, err := read(t, map[string]string{"go.mod": data})
			if err == nil || rows != nil || !strings.Contains(err.Error(), "go.mod") {
				t.Errorf("rows = %v, err = %v; want no rows and an error naming go.mod", rows, err)
			}
		})
	}
}

// TestReaderReadsADotlessModuleAReplaceCovers: a local module that a replace
// covers (require mylib v0.0.0, replace mylib => ./mylib) is a module the go
// tool builds, though its path has no dot, so go's check of a path is not
// held to it: it is a row, Replaced.
func TestReaderReadsADotlessModuleAReplaceCovers(t *testing.T) {
	t.Parallel()
	rows, err := read(t, map[string]string{"go.mod": "module x\n\nrequire mylib v0.0.0\n\nreplace mylib => ./mylib\n"})
	want := []model.Dependency{{Name: "mylib", Version: "v0.0.0", Ecosystem: model.EcosystemGo, Replaced: true}}
	if err != nil || len(rows) != 1 || rows[0] != want[0] {
		t.Errorf("rows = %v, err = %v; want %v", rows, err, want)
	}
}

// TestReaderRefusesAReplacedPathHoldingWhatAnImportPathMayNot: a replace skips
// go's registry form of a path, not the characters an import path may hold,
// so a path with an escape, a space or a bidirectional override is refused,
// naming the file, and no rows.
func TestReaderRefusesAReplacedPathHoldingWhatAnImportPathMayNot(t *testing.T) {
	t.Parallel()
	for name, path := range map[string]string{
		"an escape":                "my\x1b[2Jlib",
		"a space":                  "my lib",
		"a right-to-left override": "my\u202elib",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			data := "module x\n\nrequire \"" + path + "\" v0.0.0\n\nreplace \"" + path + "\" => ./mylib\n"
			rows, err := read(t, map[string]string{"go.mod": data})
			if err == nil || rows != nil || !strings.Contains(err.Error(), "go.mod") {
				t.Errorf("rows = %v, err = %v; want no rows and an error naming go.mod", rows, err)
			}
		})
	}
}

func TestReaderHoldsTheCapAtItsBoundary(t *testing.T) {
	t.Parallel()
	mod := "module x\n\nrequire a.b/c v1.0.0\n"
	rows, err := read(t, map[string]string{"go.mod": mod + strings.Repeat("\n", over-1-len(mod))})
	if err != nil || len(rows) != 1 {
		t.Errorf("at the cap: rows %v error %v", rows, err)
	}
	rows, err = read(t, map[string]string{"go.mod": mod + strings.Repeat("\n", over-len(mod))})
	if err == nil || len(rows) != 0 {
		t.Errorf("over the cap: rows %v error %v", rows, err)
	}
}

// TestModuleRefusesAGoModThatNamesNone: a folder's import path is the module
// and the folder, so a go.mod with no module line, or one go refuses, answers
// an error and no name.
func TestModuleRefusesAGoModThatNamesNone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ data, say string }{
		"no module line":      {"go 1.22\n", "names no module"},
		"a path go refuses":   {"module \"a b\"\n", "which go refuses"},
		"not a go.mod at all": {"\x00\x01", "not a go.mod"},
	} {
		w := porttest.NewWorld(t)
		root := w.Seed("/work/a", map[string]string{"go.mod": c.data})
		got, err := gomod.Reader{Tree: w.Ports().Tree}.Module(root, "go.mod")
		if got != "" || err == nil || !strings.Contains(err.Error(), c.say) {
			t.Errorf("%s: Module = %q, %v, want an error with %q", name, got, err, c.say)
		}
	}
}
