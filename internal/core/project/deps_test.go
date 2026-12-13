package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// over is one byte past what a manifest is read to.
const over = 8<<20 + 1

func TestReadGoModGivesEachRequire(t *testing.T) {
	t.Parallel()
	data := "module example.com/x\n\ngo 1.22\n\nrequire (\n\tgithub.com/spf13/cobra v1.10.2\n\tgolang.org/x/text v0.44.0 // indirect\n\tgithub.com/a/b v0.1.0\n)\n\nreplace golang.org/x/text => ../text\n"
	rows, finds := project.ReadGoMod("go.mod", []byte(data))
	if len(finds) != 0 {
		t.Fatalf("findings: %v", finds)
	}
	want := []project.Dependency{
		{Name: "github.com/spf13/cobra", Version: "v1.10.2", Ecosystem: "go"},
		{Name: "golang.org/x/text", Version: "v0.44.0", Ecosystem: "go"},
		{Name: "github.com/a/b", Version: "v0.1.0", Ecosystem: "go"},
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("rows = %v, want %v", rows, want)
	}
}

func TestReadGoModMalformedIsAFinding(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"no version": "module x\nrequire github.com/a/b\n",
		"binary":     "\x00\x01\x02",
		"open block": "module x\nrequire (\n\tgithub.com/a/b v1.0.0\n",
	} {
		rows, finds := project.ReadGoMod("go.mod", []byte(data))
		if len(rows) != 0 || len(finds) != 1 || finds[0].Path != "go.mod" {
			t.Errorf("%s: rows %v findings %v", name, rows, finds)
		}
	}
}

func TestReadGoModRefusesAFileOverTheCap(t *testing.T) {
	t.Parallel()
	rows, finds := project.ReadGoMod("go.mod", []byte(strings.Repeat("/", over)))
	if len(rows) != 0 || len(finds) != 1 || !strings.Contains(finds[0].Msg, "too large") {
		t.Fatalf("rows %v findings %v", rows, finds)
	}
}

func TestReadPackageJSONGivesDependenciesThenDev(t *testing.T) {
	t.Parallel()
	data := `{"name":"x","dependencies":{"zod":"^3.0.0","react":"18.2.0"},"devDependencies":{"vitest":"~2.1.0","react":"^17"}}`
	rows, finds := project.ReadPackageJSON("package.json", []byte(data))
	if len(finds) != 0 {
		t.Fatalf("findings: %v", finds)
	}
	want := []project.Dependency{
		{Name: "react", Version: "18.2.0", Ecosystem: "npm"},
		{Name: "zod", Version: "^3.0.0", Ecosystem: "npm"},
		{Name: "vitest", Version: "~2.1.0", Ecosystem: "npm"},
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("rows = %v, want %v", rows, want)
	}
}

func TestReadPackageJSONNoTablesIsNoRows(t *testing.T) {
	t.Parallel()
	rows, finds := project.ReadPackageJSON("package.json", []byte(`{"name":"x"}`))
	if len(rows) != 0 || len(finds) != 0 {
		t.Fatalf("rows %v findings %v", rows, finds)
	}
}

func TestReadPackageJSONMalformedIsAFinding(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"not json": "{nope",
		"empty":    "",
		"array":    "[]",
	} {
		rows, finds := project.ReadPackageJSON("package.json", []byte(data))
		if len(rows) != 0 || len(finds) != 1 || finds[0].Path != "package.json" {
			t.Errorf("%s: rows %v findings %v", name, rows, finds)
		}
	}
}

func TestReadPackageJSONRefusesARepeatedKey(t *testing.T) {
	t.Parallel()
	rows, finds := project.ReadPackageJSON("package.json", []byte(`{"dependencies":{"a":"1","a":"2"}}`))
	if len(rows) != 0 || len(finds) != 1 || !strings.Contains(finds[0].Msg, "not JSON") {
		t.Fatalf("rows %v findings %v", rows, finds)
	}
}

func TestReadPackageJSONRefusesATableThatIsNotAnObjectOfStrings(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"table array":  `{"dependencies":[]}`,
		"version num":  `{"dependencies":{"a":1}}`,
		"dev null":     `{"devDependencies":{"a":null}}`,
		"one bad of 2": `{"dependencies":{"a":"1","b":2}}`,
	} {
		rows, finds := project.ReadPackageJSON("package.json", []byte(data))
		if len(rows) != 0 || len(finds) != 1 || finds[0].Path != "package.json" {
			t.Errorf("%s: rows %v findings %v", name, rows, finds)
		}
	}
}

func TestReadPackageJSONRefusesAFileOverTheCap(t *testing.T) {
	t.Parallel()
	rows, finds := project.ReadPackageJSON("package.json", []byte("{}"+strings.Repeat(" ", over)))
	if len(rows) != 0 || len(finds) != 1 || !strings.Contains(finds[0].Msg, "too large") {
		t.Fatalf("rows %v findings %v", rows, finds)
	}
}

// boundary: maxManifest
//
// A manifest of exactly the cap is read; one byte more is refused, by both readers.
func TestAManifestOfExactlyTheCapIsReadAndOneByteMoreIsNot(t *testing.T) {
	t.Parallel()
	const at = over - 1
	mod := "module x\n\nrequire a.b/c v1.0.0\n"
	rows, finds := project.ReadGoMod("go.mod", []byte(mod+strings.Repeat("\n", at-len(mod))))
	if len(rows) != 1 || len(finds) != 0 {
		t.Errorf("go.mod at the cap: rows %v findings %v", rows, finds)
	}
	rows, finds = project.ReadGoMod("go.mod", []byte(mod+strings.Repeat("\n", over-len(mod))))
	if len(rows) != 0 || len(finds) != 1 || !strings.Contains(finds[0].Msg, "too large") {
		t.Errorf("go.mod over the cap: rows %v findings %v", rows, finds)
	}
	pkg := `{"dependencies":{"a":"1"}}`
	rows, finds = project.ReadPackageJSON("package.json", []byte(pkg+strings.Repeat(" ", at-len(pkg))))
	if len(rows) != 1 || len(finds) != 0 {
		t.Errorf("package.json at the cap: rows %v findings %v", rows, finds)
	}
	rows, finds = project.ReadPackageJSON("package.json", []byte(pkg+strings.Repeat(" ", over-len(pkg))))
	if len(rows) != 0 || len(finds) != 1 || !strings.Contains(finds[0].Msg, "too large") {
		t.Errorf("package.json over the cap: rows %v findings %v", rows, finds)
	}
}
