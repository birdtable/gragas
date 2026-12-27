package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestEveryNpmLineOfAProjectKeepsTheWaiver: where one line waives npm's peer
// check, every npm line of the project does, the ones before it too, and the
// sentence stays under that one alone. Another manager's lines, and those of a
// project where none waives, are as the manifests give them.
// Planted failure: npm refuses the line beside the waived one.
func TestEveryNpmLineOfAProjectKeepsTheWaiver(t *testing.T) {
	t.Parallel()
	install := func(tool string, words ...string) plugin.Tool {
		return plugin.Tool{Tool: tool, Wiring: &plugin.Wiring{Install: words}}
	}
	plain := map[string]plugin.Tool{
		"alpha": install("alpha", "npm", "install", "--save-dev", "a@1.0.0"),
		"mid":   install("mid", "npm", "install", "--save-dev", "m@1.0.0"),
		"zeta":  install("zeta", "npm", "i", "z@1.0.0"),
		"gopkg": install("gopkg", "go", "get", "-tool", "example.test/lint@v1.0.0"),
	}
	waiving := maps.Clone(plain)
	waiving["mid"] = install("mid", "npm", "install", "--save-dev", "--legacy-peer-deps", "m@1.0.0")
	const gopkg = "line<go get -tool example.test/lint@v1.0.0>"
	for name, c := range map[string]struct {
		lock     string
		released map[string]plugin.Tool
		want     []string
	}{
		"npm, one waives": {"package-lock.json", waiving, []string{
			"line<npm install --legacy-peer-deps --save-dev a@1.0.0>", gopkg,
			"line<npm install --save-dev --legacy-peer-deps m@1.0.0>", "line<npm i --legacy-peer-deps z@1.0.0>"}},
		"npm, none waives": {"package-lock.json", plain, []string{
			"line<npm install --save-dev a@1.0.0>", gopkg, "line<npm install --save-dev m@1.0.0>", "line<npm i z@1.0.0>"}},
		"pnpm": {"pnpm-lock.yaml", waiving, []string{
			"line<pnpm add --save-dev a@1.0.0>", gopkg, "line<pnpm add --save-dev m@1.0.0>", "line<pnpm add z@1.0.0>"}},
		"yarn": {"yarn.lock", waiving, []string{
			"line<yarn add --dev a@1.0.0>", gopkg, "", "line<yarn add z@1.0.0>"}},
	} {
		w := porttest.NewWorld(t)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: w.Seed("proj", map[string]string{c.lock: "{}"}), Tools: []string{"alpha", "gopkg", "mid", "zeta"},
			Released: c.released, Line: markedLine,
		})
		if err != nil {
			t.Fatal(err)
		}
		var installs []string
		for _, l := range got.Lines {
			if l.Kind != model.WiringInstall {
				continue
			}
			text := l.Text
			if name == "yarn" && l.Tool == "mid" { // no line for it: said by hand, as before
				text = ""
			}
			installs = append(installs, text)
		}
		if !slices.Equal(installs, c.want) {
			t.Errorf("%s: %q, want %q", name, installs, c.want)
		}
		for _, l := range got.Lines {
			has := l.Kind == model.WiringInstall && strings.Contains(l.Where, "needs --legacy-peer-deps too")
			if has != (name == "npm, one waives" && l.Tool == "mid") {
				t.Errorf("%s: the sentence under %s: %v", name, l.Tool, has)
			}
		}
	}
}
