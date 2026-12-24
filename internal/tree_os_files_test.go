package internal

// The rows of gate/exemptions.yaml for the files of this repository that name
// an operating system outside the host layer are the tree's, no more.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/ordered"
)

// osRows is each path the live rows of gate/exemptions.yaml give arch.ports.24.
func osRows(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "gate", "exemptions.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := ordered.ParseStrict(data)
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		t.Fatalf("gate/exemptions.yaml is no mapping: %v", err)
	}
	var rows []string
	for _, r := range ordered.Maps(doc.List("exemptions")) {
		if r.Str("rule") == "arch.ports.24" {
			rows = append(rows, r.Str("path"))
		}
	}
	return rows
}

// TestTheOsFilesOutsideTheHostLayerAreTheRows: gragas has no host layer,
// so lint/project.yml's os-host row spares no
// folder, and every Go file that names an operating system, by the test
// gragas check makes (audit.NamesAnOS), internal/host included, has its
// arch.ports.24 row in gate/exemptions.yaml or its line in
// gate/os-code-allowlist.txt, the list, which only shrinks. The rows
// name each file once, and each file the os-host row spares alone has one.
// Planted failure: an operating-system file with neither, a row whose file is
// gone or names no system, a file listed twice, a file the lint spares with
// no row, or a folder the os-host row spares.
func TestTheOsFilesOutsideTheHostLayerAreTheRows(t *testing.T) {
	t.Parallel()
	rows := osRows(t)
	if len(slices.Compact(slices.Sorted(slices.Values(rows)))) != len(rows) {
		t.Error("gate/exemptions.yaml gives one file two arch.ports.24 rows")
	}
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "vendor" || d.Name() == "node_modules" || strings.HasPrefix(d.Name(), "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_") {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		named, err := audit.NamesAnOS(d.Name(), body)
		if err != nil {
			return err
		}
		if named {
			found = append(found, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	held := osCodeHeld(t)
	for _, f := range found {
		if !slices.Contains(rows, f) && !held[f] {
			t.Errorf("%s names an operating system and has no arch.ports.24 row in gate/exemptions.yaml nor a line in %s: the code belongs to a platform library", f, osCodeAllowlist)
		}
	}
	for _, f := range rows {
		if !slices.Contains(found, f) {
			t.Errorf("gate/exemptions.yaml's arch.ports.24 row for %s names a file that is gone or names no operating system: remove the row", f)
		}
	}
	project, err := os.ReadFile(filepath.Join(root, "lint", "project.yml"))
	if err != nil {
		t.Fatal(err)
	}
	spared := regexp.MustCompile(`"!\*\*/([^"*]+\.go)"`)
	_, slot, _ := strings.Cut(string(project), "\nos-host: |")
	slot, _, _ = strings.Cut(slot, "\n\n")
	for _, m := range spared.FindAllStringSubmatch(slot, -1) {
		if !slices.Contains(rows, m[1]) {
			t.Errorf("lint/project.yml's os-host row spares %s, which has no arch.ports.24 row in gate/exemptions.yaml", m[1])
		}
	}
	// The slot's folders are the host layer for depguard and for gragas check's
	// os-files alike, and gragas has none: no folder may import golang.org/x/sys,
	// flock or gopsutil, and none is skipped by this walk.
	if folders := regexp.MustCompile(`"!\*\*/([^"*]+)/\*\*"`).FindAllStringSubmatch(slot, -1); len(folders) != 0 {
		t.Errorf("lint/project.yml's os-host row spares the folders %v: gragas has no host layer", folders)
	}
}

// osCodeHeld is each path of gate/os-code-allowlist.txt, the list of
// the files that carry operating-system code today.
func osCodeHeld(t *testing.T) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, osCodeAllowlist))
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		if path, _, _ := strings.Cut(line, " "); path != "" && !strings.HasPrefix(path, "#") {
			held[path] = true
		}
	}
	return held
}
