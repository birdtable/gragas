package coreapi

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheRecordedAnswersOfTheServedPluginsAreTaken holds the judge and the
// printing to what the served plugins really answer, each answer kept whole as
// its plugin's own case records it. Planted failure: a line's target wanted as
// a bare file name, which refuses the whole build.
func TestTheRecordedAnswersOfTheServedPluginsAreTaken(t *testing.T) {
	t.Parallel()
	tool := func(name string, names []string, requires ...string) plugin.Tool {
		b := &plugin.ManifestBuild{Names: names, Inputs: []string{}, Mark: true}
		for _, r := range requires {
			b.Requires = append(b.Requires, plugin.RequiredPackage{Name: r})
		}
		return plugin.Tool{Tool: name, Build: b}
	}
	eslint := tool("eslint", []string{"eslint.config.mjs", "eslint.shown.json"}, "typescript-eslint",
		"@eslint-community/eslint-plugin-eslint-comments", "@tanstack/eslint-plugin-query", "eslint-plugin-import-x",
		"eslint-plugin-jsx-a11y-x", "eslint-plugin-react", "@eslint-react/eslint-plugin", "eslint-plugin-react-hooks",
		"eslint-plugin-react-you-might-not-need-an-effect", "eslint-plugin-zod", "@vitest/eslint-plugin",
		"eslint-plugin-check-file", "eslint-plugin-i18next", "eslint-plugin-react-refresh", "eslint-plugin-storybook")
	tsc := tool("tsc", []string{"tsconfig.json", "tsc.shown.json"})
	root := []plugin.BuildPackage{{}}
	for _, c := range []struct {
		answer string
		tool   plugin.Tool
		asked  []plugin.BuildPackage
		// want is each line as printed, after the file it goes in
		want []string
	}{
		{"eslint", eslint, root, []string{
			`eslint.config.mjs: import gragas from "./.gragas/presets/eslint/eslint.config.mjs";`,
			`eslint.config.mjs: ...gragas,`,
		}},
		{"tsc", tsc, root, []string{`tsconfig.json: "./.gragas/presets/tsc/tsconfig.json"`}},
		{"tsc-packages", tsc, []plugin.BuildPackage{{}, {Folder: "apps/web"}}, []string{
			`tsconfig.json: "./.gragas/presets/tsc/tsconfig.json"`,
			`apps/web/tsconfig.json: "../../.gragas/presets/tsc/apps/web/tsconfig.json"`,
		}},
		// the whole answer of the served plugin, 8.0.0, to a rule at report and a value that waits:
		// Actions run 53043519379 at 8237cd962
		{"golangci-lint", tool("golangci-lint", []string{".golangci.yml", "shown.yml"}), root, nil},
		{"ast-grep", tool("ast-grep", []string{"rules.yml", "shown.json"}), root, []string{`sgconfig.yml: ".gragas/presets/ast-grep"`}},
		{"markdownlint-cli2", tool("markdownlint-cli2", []string{"shared.markdownlint.jsonc", "shown.json"}), root, []string{
			`.markdownlint.jsonc: ".gragas/presets/markdownlint-cli2/shared.markdownlint.jsonc"`,
		}},
	} {
		data, err := os.ReadFile("testdata/recorded/" + c.answer + ".json")
		if err != nil {
			t.Fatal(err)
		}
		// a case records the whole response, a binding's sample what stands in it
		var recorded struct {
			OK *plugin.BuildResponse `json:"ok"`
		}
		err = json.Unmarshal(data, &recorded)
		if recorded.OK == nil && err == nil {
			recorded.OK = &plugin.BuildResponse{}
			err = json.Unmarshal(data, recorded.OK)
		}
		if err != nil {
			t.Fatalf("%s: %v", c.answer, err)
		}
		if err := judgeReleaseBuild(c.tool, c.asked, *recorded.OK); err != nil {
			t.Errorf("%s: %v", c.answer, err)
			continue
		}
		lines, err := builtLines(c.tool, recorded.OK.Lines, "", wired{})
		if err != nil {
			t.Fatalf("%s: %v", c.answer, err)
		}
		var got []string
		for _, l := range lines {
			got = append(got, l.Place.File+": "+saidText(l))
		}
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s prints\n%s\nwant\n%s", c.answer, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}
