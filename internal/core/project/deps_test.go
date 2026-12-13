package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

func TestReadGoModGivesEachRequire(t *testing.T) {
	t.Parallel()
	data := "module example.com/x\n\ngo 1.22\n\nrequire (\n\tgithub.com/spf13/cobra v1.10.2\n\tgolang.org/x/text v0.44.0 // indirect\n)\n\nreplace golang.org/x/text => ../text\n"
	rows, finds := project.ReadGoMod("go.mod", []byte(data))
	if len(finds) != 0 {
		t.Fatalf("findings: %v", finds)
	}
	want := []project.Dependency{
		{Name: "github.com/spf13/cobra", Version: "v1.10.2", Ecosystem: "go"},
		{Name: "golang.org/x/text", Version: "v0.44.0", Ecosystem: "go"},
	}
	if len(rows) != len(want) || rows[0] != want[0] || rows[1] != want[1] {
		t.Fatalf("rows = %v, want %v", rows, want)
	}
}

func TestReadGoModMalformedIsAFindingNotAPanic(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"no version": "module x\nrequire github.com/a/b\n",
		"binary":     "\x00\x01\x02",
		"open block": "module x\nrequire (\n\tgithub.com/a/b v1.0.0\n",
		"empty":      "",
		"oversize":   strings.Repeat("// c\n", 3<<20),
	} {
		rows, finds := project.ReadGoMod("go.mod", []byte(data))
		if name == "empty" {
			if len(rows) != 0 {
				t.Errorf("%s: rows %v", name, rows)
			}
			continue
		}
		if len(rows) != 0 || len(finds) != 1 || finds[0].Path != "go.mod" {
			t.Errorf("%s: rows %v findings %v", name, rows, finds)
		}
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
	if len(rows) != len(want) {
		t.Fatalf("rows = %v", rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %v, want %v", i, rows[i], want[i])
		}
	}
}

func TestReadPackageJSONNoTablesIsNoRows(t *testing.T) {
	t.Parallel()
	rows, finds := project.ReadPackageJSON("package.json", []byte(`{"name":"x"}`))
	if len(rows) != 0 || len(finds) != 0 {
		t.Fatalf("rows %v findings %v", rows, finds)
	}
}

func TestReadPackageJSONMalformedIsAFindingNotAPanic(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"not json":      "{nope",
		"empty":         "",
		"array":         "[]",
		"table array":   `{"dependencies":[]}`,
		"version num":   `{"dependencies":{"a":1}}`,
		"dev version":   `{"devDependencies":{"a":null}}`,
		"duplicate key": `{"dependencies":{"a":"1","a":"2"}}`,
	} {
		rows, finds := project.ReadPackageJSON("package.json", []byte(data))
		if len(rows) != 0 || len(finds) == 0 || finds[0].Path != "package.json" {
			t.Errorf("%s: rows %v findings %v", name, rows, finds)
		}
	}
}
