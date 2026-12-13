package coreapi_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// extendsPlugin is a plugin whose tool's config extends the installed build,
// by an import whose target names {build}, read from the release by locate.
func extendsPlugin(tool string) *porttest.StandinPlugin {
	p := wiringPlugin(tool, &plugin.Wiring{
		Import:  &plugin.WiringImport{At: "/extends", Form: plugin.WiringFormString, Target: "{build}/recommended"},
		Install: []string{"npm", "install", "--save-dev", "{source}@{version}"},
	})
	l := plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}
	p.Facts.Locate = &plugin.Locate{Npm: &l}
	return p
}

// placePlugin is a plugin whose tool cannot extend a build: init places the
// names of place below .gragas/presets/<tool>/ and the setting points the
// tool at one.
func placePlugin(tool string, place []string, s *plugin.Setting) *porttest.StandinPlugin {
	p := wiringPlugin(tool, &plugin.Wiring{Install: []string{"go", "get", "-tool", "{source}@{version}"}})
	p.Facts.Extends = false
	p.Facts.Place, p.Facts.Setting = place, s
	return p
}

// placeWorld is a project whose plugins are the ones given, by tool.
func placeWorld(t *testing.T, plugins ...*porttest.StandinPlugin) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{})
	for _, p := range plugins {
		w.PluginsOf().Install(string(root), model.PluginRef{Name: p.Facts.Name, Version: "1.0.0"}, p)
	}
	return w, root
}

// buildIs is a reader of the release that answers name for any locate.
func buildIs(name string) func(context.Context, plugin.Locate) (string, error) {
	return func(context.Context, plugin.Locate) (string, error) { return name, nil }
}

// placeAsk is the ask of a wiring for tools, at the pin source@version.
func placeAsk(root model.Root, tools ...string) coreapi.ProjectWiringAsk {
	return coreapi.ProjectWiringAsk{
		Root: root, Tools: tools, Ignore: ".gragas/state.yaml", Line: markedLine,
		Source: "example.com/book", Version: "1.2.0", Build: buildIs("@acme/lint-config"),
	}
}

func atSetting(file string) *plugin.Setting {
	return &plugin.Setting{At: &plugin.SettingAt{File: file, At: "/config", Form: plugin.WiringFormString}}
}

// TestOnlyTheToolThatCannotExtendGetsAFile: of a plugin that extends and one
// that cannot, only the second gets a placed file and a setting line; the
// first gets the extends line with {build} filled from the release, and each
// gets its install line with the pin filled in. Planted failure: a file placed
// for a tool that extends, the extends line printing the template, or no
// setting printed for the placed file.
func TestOnlyTheToolThatCannotExtendGetsAFile(t *testing.T) {
	t.Parallel()
	// the plugin that extends names a file to place too, which the opener
	// would refuse: the wiring places nothing for it all the same
	stylist := extendsPlugin("stylist")
	stylist.Facts.Place, stylist.Facts.Setting = []string{"stylist.json"}, atSetting("stylist.json")
	w, root := placeWorld(t, stylist, placePlugin("vetter", []string{"vetter.yml"}, atSetting("vetter.yml")))
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), placeAsk(root, "stylist", "vetter"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []model.WiringPlaced{{Tool: "vetter", Path: ".gragas/presets/vetter/vetter.yml"}}; !reflect.DeepEqual(got.Placed, want) {
		t.Errorf("placed = %+v; want %+v", got.Placed, want)
	}
	want := []model.WiringLine{
		{Kind: model.WiringImport, Tool: "stylist", Text: "@acme/lint-config/recommended", Where: "the config of stylist at /extends, as a string"},
		{Kind: model.WiringInstall, Tool: "stylist", Text: "line<npm install --save-dev example.com/book@1.2.0>", Where: "a shell, run once, to get stylist"},
		{Kind: model.WiringSetting, Tool: "vetter", Text: ".gragas/presets/vetter/vetter.yml", Where: "the config of vetter at /config, as a string"},
		{Kind: model.WiringInstall, Tool: "vetter", Text: "line<go get -tool example.com/book@1.2.0>", Where: "a shell, run once, to get vetter"},
	}
	if len(got.Lines) < len(want) || !reflect.DeepEqual(got.Lines[:len(want)], want) {
		t.Errorf("lines = %+v\nwant first %+v", got.Lines, want)
	}
}

// TestTheSettingOnACommandLineFillsTheFileAndIsMadeByTheLineMaker: a setting
// of words gets {file} filled with the placed file's path, and the line is the
// line maker's. Planted failure: the words joined by hand, or the hole left.
func TestTheSettingOnACommandLineFillsTheFileAndIsMadeByTheLineMaker(t *testing.T) {
	t.Parallel()
	s := &plugin.Setting{Argv: &plugin.SettingArgv{File: "vet.toml", Argv: []string{"--config", "{file}"}}}
	w, root := placeWorld(t, placePlugin("vetter", []string{"vet.toml"}, s))
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), placeAsk(root, "vetter"))
	if err != nil {
		t.Fatal(err)
	}
	want := model.WiringLine{Kind: model.WiringSetting, Tool: "vetter", Text: "line<--config .gragas/presets/vetter/vet.toml>", Where: "the words of the command line that runs vetter"}
	if !reflect.DeepEqual(got.Lines[0], want) {
		t.Errorf("setting = %+v; want %+v", got.Lines[0], want)
	}
}

// TestAnExtendsTargetIsShownAsTextAndNeverRun: a build name with a control is
// printed through plugin.Shown, so no escape reaches the terminal. Planted
// failure: the build's name printed raw.
func TestAnExtendsTargetIsShownAsTextAndNeverRun(t *testing.T) {
	t.Parallel()
	w, root := placeWorld(t, extendsPlugin("stylist"))
	ask := placeAsk(root, "stylist")
	ask.Build = buildIs("evil\u001b[2J")
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(got.Lines[0].Text, '\u001b') {
		t.Errorf("the extends line carries a control: %q", got.Lines[0].Text)
	}
}

// TestTheWiringRefusesWhatNamesNoRealTargetOrNoOneStep: each answer of a
// plugin that would print an extends line with no real target, place a file
// outside .gragas/presets/<tool>/, or place one with no setting, ends the
// wiring naming the tool, and no line or file is given. Planted failure: any
// of these let through to the plan.
func TestTheWiringRefusesWhatNamesNoRealTargetOrNoOneStep(t *testing.T) {
	t.Parallel()
	noLocate := extendsPlugin("stylist")
	noLocate.Facts.Locate = nil
	buildErr := errors.New("the release holds no manifest")
	for _, c := range []struct {
		name  string
		p     *porttest.StandinPlugin
		build func(context.Context, plugin.Locate) (string, error)
		said  string
	}{
		{"{build} with no locate", noLocate, buildIs("x"), "no locate"},
		{"{build} with no reader of the release", extendsPlugin("stylist"), nil, "no locate"},
		{"{build} the release cannot name", extendsPlugin("stylist"), func(context.Context, plugin.Locate) (string, error) { return "", buildErr }, "the release holds no manifest"},
		{"a name that climbs", placePlugin("vetter", []string{".."}, atSetting("..")), buildIs("x"), "not one name below"},
		{"a name with a separator", placePlugin("vetter", []string{"a/b"}, atSetting("a/b")), buildIs("x"), "not one name below"},
		{"a name with a backslash", placePlugin("vetter", []string{"a" + `\` + "b"}, atSetting("a"+`\`+"b")), buildIs("x"), "not one name below"},
		{"an absolute name", placePlugin("vetter", []string{"/vetter.yml"}, atSetting("/vetter.yml")), buildIs("x"), "not one name below"},
		{"an empty name", placePlugin("vetter", []string{""}, atSetting("")), buildIs("x"), "not one name below"},
		{"a name over the bound", placePlugin("vetter", []string{strings.Repeat("a", 129)}, atSetting("a")), buildIs("x"), "not one name below"},
		{"a tool that is no folder name", placePlugin("../vetter", []string{"v.yml"}, atSetting("v.yml")), buildIs("x"), "not one folder name"},
		{"no setting", placePlugin("vetter", []string{"v.yml"}, nil), buildIs("x"), "no one setting"},
		{"a setting of both forms", placePlugin("vetter", []string{"v.yml"}, &plugin.Setting{At: atSetting("v.yml").At, Argv: &plugin.SettingArgv{File: "v.yml", Argv: []string{"{file}"}}}), buildIs("x"), "no one setting"},
		{"a setting whose file climbs", placePlugin("vetter", []string{"v.yml"}, atSetting("../v.yml")), buildIs("x"), "not one name of place"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, root := placeWorld(t, c.p)
			ask := placeAsk(root, c.p.Facts.Tool)
			ask.Build = c.build
			got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
			if err == nil || !strings.Contains(err.Error(), c.said) || len(got.Lines) != 0 || len(got.Placed) != 0 {
				t.Errorf("got %+v, %v; want refused saying %q", got, err, c.said)
			}
		})
	}
}
