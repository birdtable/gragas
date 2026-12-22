package internal

import (
	"strings"
	"testing"
)

// cgoLintProblems is what is wrong with the golangci-lint run of a lint
// member: it runs with cgo on, over every package, and takes no list of the
// packages that leave the store out.
func cgoLintProblems(section string) []string {
	var problems []string
	if !strings.Contains(section, "CGO_ENABLED=1 {{.TOOLS}}/golangci-lint") {
		problems = append(problems, "the run does not set CGO_ENABLED=1")
	}
	if strings.Contains(section, "CGO_ENABLED=0") {
		problems = append(problems, "the run turns cgo off")
	}
	if !strings.Contains(section, " ./... ||") {
		problems = append(problems, "the run does not read ./...")
	}
	if strings.Contains(section, "cgo-free") {
		problems = append(problems, "the run takes a list that leaves the store out")
	}
	return problems
}

// TestLintAndLintDiffReadEveryPackageWithCgoOn holds that the two lint
// members run with cgo on over ./..., so the store and every package that
// imports it are linted. Planted failure: each member turned back to cgo off
// over the list of packages without cgo.
func TestLintAndLintDiffReadEveryPackageWithCgoOn(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"lint", "lint-diff-system"} {
		section := taskSection(t, name)
		if got := cgoLintProblems(section); len(got) != 0 {
			t.Errorf("%s: %q", name, got)
		}
		plant := strings.Replace(section, "CGO_ENABLED=1 {{.TOOLS}}/golangci-lint", "CGO_ENABLED=0 {{.TOOLS}}/golangci-lint", 1)
		plant = strings.Replace(plant, " ./... ||", " $pkgs ||", 1)
		if got := cgoLintProblems(plant); len(got) != 3 {
			t.Errorf("%s: the plant of cgo off over a list is read as %q, want three problems", name, got)
		}
	}
}

// cgoBuildProblems is what is wrong with the build task: cmd/gragas imports
// DuckDB, which has no build without cgo.
func cgoBuildProblems(section string) []string {
	if !strings.Contains(section, "CGO_ENABLED=1 go build") || strings.Contains(section, "CGO_ENABLED=0") {
		return []string{"the build does not run with cgo on"}
	}
	return nil
}

// TestTheBuildTaskBuildsWithCgoOn holds build, a member of the release tier, to
// cgo on. Planted failure: the build turned back to cgo off.
func TestTheBuildTaskBuildsWithCgoOn(t *testing.T) {
	t.Parallel()
	section := taskSection(t, "build")
	if got := cgoBuildProblems(section); len(got) != 0 {
		t.Errorf("build: %q", got)
	}
	plant := strings.Replace(section, "CGO_ENABLED=1 go build", "CGO_ENABLED=0 go build", 1)
	if got := cgoBuildProblems(plant); len(got) != 1 {
		t.Errorf("the plant of cgo off is read as %q, want one problem", got)
	}
}
