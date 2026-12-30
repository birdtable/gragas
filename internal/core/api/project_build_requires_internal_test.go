package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPackageTheProjectLacksIsNotedWithItsInstallLine. Risk: a built file
// needs a package, the person is told no way to get it, or is told a line a
// shell reads as other words.
func TestAPackageTheProjectLacksIsNotedWithItsInstallLine(t *testing.T) {
	t.Parallel()
	m := plugin.Tool{Tool: "standin",
		Build:  &plugin.ManifestBuild{Requires: []plugin.RequiredPackage{{Name: "needed", Versions: ">=8 <10"}}},
		Wiring: &plugin.Wiring{InstallPlugin: []string{"npm", "install", "--save-dev", "{name}@{versions}"}}}
	got := plugin.BuildResponse{Requires: []plugin.Requirement{
		{Name: "needed", Rules: []string{"go.a.2"}}, {Name: "needed", Rules: []string{"go.a.1"}}}}
	const bare = "the file of standin needs the package needed, for go.a.1, go.a.2"
	const lined = bare + ": install it by npm install --save-dev 'needed@>=8 <10'"
	const ranged = bare + ", at the versions >=8 <10"
	const waived = bare + ": install it by npm install --legacy-peer-deps --save-dev 'needed@>=8 <10'"
	words := func([]string) (string, error) { return "", model.ErrInWords }
	hidden := func(s string) string { return strings.ReplaceAll(s, "--save-dev", "***") }
	for _, c := range []struct {
		name  string
		files map[string]string
		line  LineMaker
		say   func(string) string
		want  []string
	}{
		{"no package.json", nil, spacedLine, asIs, []string{lined}},
		{"another package declared", map[string]string{"package.json": `{"dependencies":{"other":"1"}}`}, spacedLine, asIs, []string{lined}},
		{"a dependency", map[string]string{"package.json": `{"dependencies":{"needed":"9"}}`}, spacedLine, asIs, nil},
		{"a development one of a folder below", map[string]string{"web/package.json": `{"devDependencies":{"needed":"9"}}`}, spacedLine, asIs, nil},
		{"no line maker", nil, nil, asIs, []string{ranged}},
		{"a line with a hidden word", nil, spacedLine, hidden, []string{ranged}},
		{"a shell with no line", nil, words, asIs, []string{bare + `: to install it, run the program "npm" "install" "--save-dev" "needed@>=8 <10" (the program, then its words), by hand`}},
	} {
		w := porttest.NewWorld(t)
		o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", c.files), line: c.line}
		var to toPlace
		o.noteRequires(m, []unit{{dir: "."}, {dir: "web"}}, got, &to)
		var said []string
		for _, say := range to.said {
			said = append(said, say(c.say))
		}
		if !slices.Equal(said, c.want) {
			t.Errorf("%s: said %q, want %q", c.name, said, c.want)
		}
	}
	w := porttest.NewWorld(t)
	o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), line: spacedLine, peersWaived: true}
	var to toPlace
	o.noteRequires(m, nil, got, &to)
	if !slices.Equal(to.notes, []string{waived}) {
		t.Errorf("beside a tool that waives: said %q, want %q", to.notes, waived)
	}
}
