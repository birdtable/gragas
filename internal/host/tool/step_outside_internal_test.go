package tool

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheFixOfANodeToolInstallsItsPackageAlone. Risk: the whole set installed
// outside the project, which npm refuses.
func TestTheFixOfANodeToolInstallsItsPackageAlone(t *testing.T) {
	t.Parallel()
	node := readyFix(grant{id: "eslint", versions: ">=10 <11", script: &plugin.ProgramScript{Manifest: "node_modules/eslint/package.json"}})
	if !strings.Contains(node, `npm install --prefix <folder-outside-the-project>/eslint "eslint@>=10 <11"`) {
		t.Errorf("a node tool: %q", node)
	}
	scoped := readyFix(grant{id: "ast-grep", versions: "0.51.0", at: "node_modules/@ast-grep/cli/ast-grep"})
	if !strings.Contains(scoped, `"@ast-grep/cli@0.51.0"`) {
		t.Errorf("a scoped package: %q", scoped)
	}
	if machine := readyFix(grant{id: "golangci-lint", versions: ">=2"}); strings.Contains(machine, "npm") {
		t.Errorf("a tool of the machine: %q", machine)
	}
}
