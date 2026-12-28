package coreapi

import (
	"os"
	"strings"
	"testing"
)

// A project that copies the workflow of docs/checks.md and runs a linter in
// the same job has that step read as run: the page writes to GITHUB_ENV and
// GITHUB_PATH only what init's own workflow writes. Its checkout takes the
// history check compares with.
func TestTheWorkflowOfTheChecksPageLetsALaterStepRun(t *testing.T) {
	t.Parallel()
	page, err := os.ReadFile("../../../docs/checks.md")
	if err != nil {
		t.Fatal(err)
	}
	_, after, found := strings.Cut(strings.ReplaceAll(string(page), "\r\n", "\n"), "and the workflow below keeps to each")
	_, after, open := strings.Cut(after, "```yaml\n")
	workflow, _, closed := strings.Cut(after, "```")
	if !found || !open || !closed {
		t.Fatal("docs/checks.md has no workflow of a project's CI")
	}
	if !strings.Contains(workflow, "          fetch-depth: 0\n") {
		t.Error("the page's checkout takes no history, so check finds no merge base")
	}
	if !strings.Contains(workflow, "          GRAGAS_BASE_REF: origin/${{ github.base_ref || github.event.repository.default_branch }}\n") {
		t.Error("the page's check step names no base, so check finds no merge base")
	}
	if got := ShippedWords().read.ReadCIRun("ci.yml", []byte(workflow), "gragas check --ci", "."); !got.Held {
		t.Errorf("the page's check step: %+v, want it read as the CI line", got)
	}
	workflow += "      - run: golangci-lint run\n"
	if got := ShippedWords().read.ReadCIRun("ci.yml", []byte(workflow), "golangci-lint run", "."); !got.Held {
		t.Errorf("a linter's step after the page's: %+v, want it read as run", got)
	}
}
