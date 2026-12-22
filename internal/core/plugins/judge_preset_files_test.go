package plugins_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestJudgeHoldsPresetMoreToTheFeature: preset.more with no preset-files in
// needs is refused at /preset/more, and preset-files with no more at /needs/0.
// Risk: a manifest that names further files without the feature is opened, and
// the engine writes the first and drops the rest without a word.
func TestJudgeHoldsPresetMoreToTheFeature(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		needs      []string
		more       []plugin.PresetExtra
		path, says string
	}{
		"more with no preset-files in needs": {
			[]string{}, []plugin.PresetExtra{{}}, "/preset/more", "needs does not name preset-files",
		},
		"preset-files in needs with no more": {
			[]string{plugin.FeaturePresetFiles}, nil, "/needs/0", "holds no preset.more",
		},
	} {
		m := counting()
		m.Baseline, m.Needs = nil, row.needs
		if m.Preset == nil {
			m.Preset = &plugin.ManifestPreset{Path: "tool.json"}
		}
		m.Preset.More = row.more
		me := refusal(t, m)
		if me.Path != row.path || !strings.Contains(me.Why, row.says) {
			t.Errorf("%s: refused at %q: %s; want %q, saying %q", name, me.Path, me.Why, row.path, row.says)
		}
	}
}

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

// TestJudgeHoldsFurtherPresetFilesApart: several files with the feature are
// nothing to Judge; a file that is one name with another, or a folder of it,
// is refused.
// Risk: one file of two is written over the other on a disk that folds case.
func TestJudgeHoldsFurtherPresetFilesApart(t *testing.T) {
	t.Parallel()
	if err := plugins.Judge(severalFiles()); err != nil {
		t.Fatalf("Judge = %v, want nil", err)
	}
	for name, row := range map[string]struct {
		plant      func(m *plugin.Tool)
		path, says string
	}{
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

// TestJudgeHoldsPresetMoreToItsCount (boundary: maxMore): sixteen further
// files pass and seventeen are refused at /preset/more.
// Risk: a manifest the schema refuses is opened.
func TestJudgeHoldsPresetMoreToItsCount(t *testing.T) {
	t.Parallel()
	for n, at := range map[int]string{16: "", 17: "/preset/more"} {
		m := severalFiles()
		extra := m.Preset.More[0]
		m.Preset.More = nil
		for i := range n {
			e := extra
			e.Path = fmt.Sprintf("conf/more%d.json", i)
			m.Preset.More = append(m.Preset.More, e)
		}
		if at == "" {
			if err := plugins.Judge(m); err != nil {
				t.Errorf("Judge of %d further files = %v, want nil", n, err)
			}
		} else if me := refusal(t, m); me.Path != at {
			t.Errorf("%d further files: refused at %q: %s; want %q", n, me.Path, me.Why, at)
		}
	}
}
