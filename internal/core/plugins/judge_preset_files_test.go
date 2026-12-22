package plugins_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// severalFiles is the good manifest with two further preset files and the
// feature preset-files needed.
func severalFiles() plugin.Tool {
	m := good()
	m.Needs = []string{plugin.FeaturePresetFiles}
	p := *m.Preset
	p.More = []plugin.PresetExtra{{Path: "conf/library.json"}, {Path: "conf/app.json"}}
	m.Preset = &p
	return m
}

// TestJudgeHoldsFurtherPresetFilesToTheFeature: preset.more with preset-files
// in needs is nothing to Judge; one without the other is refused, and so is a
// file that is one name with another, or a folder of it.
// Risk: an engine without the feature writes a part of a preset, or one file
// of two is written over the other on a disk that folds case.
func TestJudgeHoldsFurtherPresetFilesToTheFeature(t *testing.T) {
	t.Parallel()
	if err := plugins.Judge(severalFiles()); err != nil {
		t.Fatalf("Judge = %v, want nil", err)
	}
	for name, row := range map[string]struct {
		plant      func(m *plugin.Tool)
		path, says string
	}{
		"more with no preset-files in needs": {
			func(m *plugin.Tool) { m.Needs = []string{} },
			"/preset/more", "needs does not name preset-files",
		},
		"preset-files in needs with no more": {
			func(m *plugin.Tool) { m.Preset.More = nil },
			"/needs/0", "declares no further preset file",
		},
		"the first file again, in another case": {
			func(m *plugin.Tool) { m.Preset.More[1].Path = strings.ToUpper(m.Preset.Path) },
			"/preset/more/1/path", "one name",
		},
		"a folder of another": {
			func(m *plugin.Tool) { m.Preset.More[1].Path = "conf" },
			"/preset/more/1/path", "a folder of the other",
		},
		"a .git folder": {
			func(m *plugin.Tool) { m.Preset.More[0].Path = ".git/config" },
			"/preset/more/0/path", ".git",
		},
	} {
		m := severalFiles()
		row.plant(&m)
		me := refusal(t, m)
		if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}

// TestAPresetAnswerHoldsEveryDeclaredFileOnce: the answer to a manifest of
// several files holds each of them once, in any order, and nothing else.
// Risk: a part of a preset written as the whole, or a file the manifest never
// declared.
func TestAPresetAnswerHoldsEveryDeclaredFileOnce(t *testing.T) {
	t.Parallel()
	m := severalFiles()
	file := func(p string) plugin.PresetFile { return plugin.PresetFile{Path: p, Text: "x\n"} }
	first, lib, app := file(m.Preset.Path), file("conf/library.json"), file("conf/app.json")
	for name, row := range map[string]struct {
		files []plugin.PresetFile
		at    string
	}{
		"every file":        {[]plugin.PresetFile{app, first, lib}, ""},
		"one short":         {[]plugin.PresetFile{first, lib}, "/files"},
		"one twice":         {[]plugin.PresetFile{first, lib, lib}, "/files/2/path"},
		"one not declared":  {[]plugin.PresetFile{first, lib, file("other.json")}, "/files/2/path"},
		"one more than all": {[]plugin.PresetFile{first, lib, app, app}, "/files/3"},
	} {
		err := plugins.JudgePreset(m, plugin.PresetResponse{Files: row.files})
		var ae *plugin.AnswerError
		switch {
		case row.at == "" && err != nil:
			t.Errorf("%s: refused: %v", name, err)
		case row.at != "" && (!errors.As(err, &ae) || ae.Path != row.at):
			t.Errorf("%s: err = %v, want an AnswerError at %q", name, err, row.at)
		}
	}
}
