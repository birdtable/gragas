package internal

// The packages of this repository that are still serial: they are the exclusion
// of paralleltest and tparallel in its lint config, no more, and each still has
// a serial test.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestTheSerialPackagesAreTheLintsExclusion: gate/serial-packages.txt lists
// each package once, sorted, with a test file in it, and the exclusion of paralleltest and tparallel in
// .golangci.yml spares those packages and no other.
// Planted failure: a package in the exclusion and not the list, or in the
// list and not the exclusion, or listed twice.
func TestTheSerialPackagesAreTheLintsExclusion(t *testing.T) {
	t.Parallel()
	list := serialPackages(t)
	if !slices.IsSorted(list) || len(slices.Compact(slices.Clone(list))) != len(list) {
		t.Error("gate/serial-packages.txt is not sorted, one package a line")
	}
	var spared []exclusion
	for _, r := range exclusions(t) {
		if slices.Contains(r.linters, "paralleltest") || slices.Contains(r.linters, "tparallel") {
			spared = append(spared, r)
			if !slices.Contains(r.linters, "paralleltest") || !slices.Contains(r.linters, "tparallel") || r.text != "" {
				t.Errorf("the exclusion %q names one of the two linters, or only some of their findings: it names both, whole", r.path)
			}
		}
	}
	if len(spared) != 1 {
		t.Fatalf("%d exclusions of paralleltest or tparallel: one rule holds the list", len(spared))
	}
	rule := regexp.MustCompile(spared[0].path)
	for _, pkg := range list {
		tests, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(pkg), "*_test.go"))
		if len(tests) == 0 {
			t.Errorf("%s is listed as serial and has no test file", pkg)
		}
		if !rule.MatchString(pkg + "/x_test.go") {
			t.Errorf("%s is listed in gate/serial-packages.txt and not excluded from the lint", pkg)
		}
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") && path != root || d.Name() == "testdata" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || d.IsDir() || !strings.HasSuffix(rel, "_test.go") {
			return err
		}
		if pkg := filepath.ToSlash(filepath.Dir(rel)); rule.MatchString(filepath.ToSlash(rel)) && !slices.Contains(list, pkg) {
			t.Errorf("%s is excluded from the lint and not listed in gate/serial-packages.txt", pkg)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// withoutSerialExclusion is the lint config with the rule that spares the
// serial packages taken out: the rule's line and the linters line under it.
func withoutSerialExclusion(cfg string) (string, bool) {
	lines := strings.Split(cfg, "\n")
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "linters: [paralleltest, tparallel]" && strings.Contains(lines[i-1], "- path: ^(") {
			return strings.Join(slices.Concat(lines[:i-1], lines[i+1:]), "\n"), true
		}
	}
	return cfg, false
}

// findingPackage reads the package folder of a finding line of the lint.
var findingPackage = regexp.MustCompile(`(?m)^(\S+)/[^/\s]+_test\.go:\d+:\d+: `)

// staleSerial are the listed packages the lint, with the exclusion dropped,
// finds nothing in, and the packages it finds something in that are not listed.
func staleSerial(list []string, out string) (stale, unlisted []string) {
	found := map[string]bool{}
	for _, m := range findingPackage.FindAllStringSubmatch(out, -1) {
		found[m[1]] = true
		if !slices.Contains(list, m[1]) && !slices.Contains(unlisted, m[1]) {
			unlisted = append(unlisted, m[1])
		}
	}
	for _, pkg := range list {
		if !found[pkg] {
			stale = append(stale, pkg)
		}
	}
	return stale, unlisted
}

// TestAListedPackageStillHasASerialTest runs the pinned golangci-lint with
// paralleltest and tparallel alone over the listed packages, the exclusion
// dropped: a listed package it finds nothing in has become parallel and leaves
// gate/serial-packages.txt. It lints those packages
// alone, not the whole tree: a serial test in a package not listed is the
// ordinary lint's finding, since the exclusion spares the listed packages
// only, and TestTheSerialPackagesAreTheLintsExclusion holds the two together.
// Planted failure: t.Parallel in every test of a listed package, which stays
// listed.
func TestAListedPackageStillHasASerialTest(t *testing.T) {
	t.Parallel()
	list := serialPackages(t)
	if stale, unlisted := staleSerial([]string{"a", "b"}, "a/x_test.go:3:1: Function TestA missing t.Parallel (paralleltest)\nc/y_test.go:4:1: x (tparallel)\n"); !slices.Equal(stale, []string{"b"}) || !slices.Equal(unlisted, []string{"c"}) {
		t.Fatalf("the check does not tell a stale package from an unlisted one: %v, %v", stale, unlisted)
	}
	cfg, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(repoLintConfig)))
	if err != nil {
		t.Fatal(err)
	}
	bare, ok := withoutSerialExclusion(string(cfg))
	if !ok {
		t.Fatal(".golangci.yml has no exclusion rule of paralleltest and tparallel to drop")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	confDir := testenv.TempDir(t)
	conf := filepath.Join(confDir, "golangci.yml")
	if err := os.WriteFile(conf, []byte(bare), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := pinnedLint(t)
	module := regexp.MustCompile(`(?m)^module (\S+)$`).FindStringSubmatch(read(t, "go.mod"))
	if module == nil {
		t.Fatal("go.mod names no module")
	}
	out := serialLintOutput(t, bin, abs, module[1], conf, list)
	// The lint names a file by its absolute path, resolved through any link.
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		t.Fatal(err)
	}
	out = strings.ReplaceAll(out, filepath.ToSlash(real)+"/", "")
	stale, unlisted := staleSerial(list, out)
	for _, pkg := range stale {
		t.Errorf("%s is listed as serial and has no serial test: take it off gate/serial-packages.txt and its exclusion", pkg)
	}
	for _, pkg := range unlisted {
		t.Errorf("%s has serial tests and is not listed: make them parallel, or give each a serial: reason", pkg)
	}
}

// serialPackages are the packages gate/serial-packages.txt lists.
func serialPackages(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "gate", "serial-packages.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for l := range strings.SplitSeq(string(data), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			list = append(list, l)
		}
	}
	return list
}
