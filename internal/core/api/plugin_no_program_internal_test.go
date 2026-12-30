package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPluginThatStartsNoProgramIsBoundByTheInstalledPackage: the version is
// the one the installed package's own manifest says, the package found from the
// config's folder upward, the nearest first and never above the root. A package
// that is missing, reached by a link out of the project, or of no readable
// version, one outside tool_versions, and a release that is not known are each
// not ready and say what to install.
//
// Risk: a config is judged with a version nobody read, or with one that a
// folder outside the project says.
func TestAPluginThatStartsNoProgramIsBoundByTheInstalledPackage(t *testing.T) {
	t.Parallel()
	const at = "node_modules/@example/rulebook"
	pkg := func(version string) string { return `{"name":"@example/rulebook","version":` + version + "}\n" }
	for name, c := range map[string]struct {
		files   map[string]string
		link    string // where at leads, "" for no link
		from    string
		unknown bool   // no release is known
		version string // "" for not ready
		says    string
	}{
		"installed":                 {files: map[string]string{at + "/package.json": pkg(`"7.1.0"`)}, from: ".", version: "7.1.0"},
		"found above the config":    {files: map[string]string{at + "/package.json": pkg(`"7.1.0"`)}, from: "web/app", version: "7.1.0"},
		"the nearest is taken":      {files: map[string]string{at + "/package.json": pkg(`"7.1.0"`), "web/" + at + "/package.json": pkg(`"8.0.0"`)}, from: "web/app", version: "8.0.0"},
		"a folder above the root":   {files: map[string]string{at + "/package.json": pkg(`"7.1.0"`)}, from: "../..", version: "7.1.0"},
		"linked inside the project": {files: map[string]string{"store/package.json": pkg(`"7.1.0"`)}, link: "../../store", from: ".", version: "7.1.0"},
		"missing":                   {from: "web", says: "the package @example/rulebook is not installed"},
		"linked out of the project": {link: "../../../elsewhere", from: ".", says: "leads out of the project"},
		"no version":                {files: map[string]string{at + "/package.json": `{"name":"@example/rulebook"}` + "\n"}, from: ".", says: "could not be read"},
		"another version":           {files: map[string]string{at + "/package.json": pkg(`"6.0.0"`)}, from: ".", says: "is not inside"},
		"no release known":          {files: map[string]string{at + "/package.json": pkg(`"7.1.0"`)}, from: ".", unknown: true, says: "which release the project follows is not known"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed("/proj", c.files)
			w.Seed("/elsewhere", map[string]string{"package.json": pkg(`"7.1.0"`)})
			w.SeedOutside("/elsewhere/package.json", pkg(`"7.1.0"`))
			if c.link != "" {
				w.Link(root, at, c.link)
			}
			p := w.Ports()
			of := atRelease(p.Tree, w.Seed("/book", map[string]string{"package.json": pkg(`"7.1.0"`)}), nil)
			in := packagesOf{tree: p.Tree, of: &of, from: c.from}
			if c.unknown {
				in.of = nil
			}
			from := "node_modules"
			m := plugin.Tool{Tool: "checks", ToolVersions: ">=7.0.0 <9.0.0", Needs: []string{plugin.FeatureNoProgram}, Programs: []plugin.Program{}, ResolveFrom: &from,
				Locate: &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}}
			steps, err := bindSteps(t.Context(), p.Steps, plugin.Scope{Manifest: m, Root: root, Floor: plugin.LevelIsolated, Note: noNote,
				Scratch: model.Scratch{Dir: "/scratch/a", Level: model.Isolated, Seconds: 60}}, in)
			if c.version != "" {
				if err != nil {
					t.Fatalf("bindSteps = %v, want version %s", err, c.version)
				}
				if got := steps.Tool(); got.Version != c.version || got.Path != "" {
					t.Errorf("the tool = %+v, want version %s and no program", got, c.version)
				}
				return
			}
			if !errors.Is(err, port.ErrStepNotReady) || !strings.Contains(err.Error(), c.says) {
				t.Errorf("bindSteps = %v, want not ready saying %q", err, c.says)
			}
		})
	}
}
