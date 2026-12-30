package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestANodeToolGetsItsOwnPackageOutsideTheProject. Risk: a printed install that
// npm refuses, or a package's script run by a flag nobody chose.
func TestANodeToolGetsItsOwnPackageOutsideTheProject(t *testing.T) {
	t.Parallel()
	programs := []modelplugin.Program{{Script: &modelplugin.ProgramScript{ID: "eslint", Manifest: "node_modules/eslint/package.json"}}}
	words := []string{"npm", "install", "--save-dev", "eslint-plugin-react@7.37.5", "eslint@10.16.0"}
	got, err := outsideLines("eslint", programs, words, ProjectWiringAsk{Root: model.Root("/work/shop")})
	if err != nil || len(got) != 2 {
		t.Fatalf("lines: %+v, %v", got, err)
	}
	if got[0].Text != "npm install --prefix <folder-outside-the-project>/eslint eslint@10.16.0" {
		t.Errorf("the install is %q", got[0].Text)
	}
	if got[1].Text != "eslint@10.16.0: <folder-outside-the-project>/eslint/node_modules/.bin/eslint" || !strings.Contains(got[1].Where, "/work/shop") {
		t.Errorf("the entry is %q, %q", got[1].Text, got[1].Where)
	}
	here, err := outsideLines("eslint", programs, words, ProjectWiringAsk{Root: model.Root("/work/shop"), ToolsFile: "/cfg/tools.yaml"})
	if err != nil || len(here) != 2 || !strings.Contains(here[1].Where, "or the tools file /cfg/tools.yaml, which starts with version: 1") {
		t.Errorf("the entry does not name this machine's tools file: %+v, %v", here, err)
	}
	bare := []string{"npm", "install", "--save-dev", "eslint", "eslint@latest"}
	if none, err := outsideLines("eslint", programs, bare, ProjectWiringAsk{}); err != nil || none != nil {
		t.Errorf("words that pin no version get %+v, %v", none, err)
	}
	machine := []modelplugin.Program{{Found: &modelplugin.ProgramFound{}}}
	if none, err := outsideLines("golangci-lint", machine, words, ProjectWiringAsk{}); err != nil || none != nil {
		t.Errorf("a tool of the machine gets %+v, %v", none, err)
	}
}
