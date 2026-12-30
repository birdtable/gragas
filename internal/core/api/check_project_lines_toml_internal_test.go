package coreapi

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAConfigInTOMLIsReadAsTOML: a line asked of a TOML config is found there,
// one taking the tool's default rules asks for none, and a text that does not
// parse is a row. Planted failure: the text read as YAML, or the path advised
// beside useDefault. Risk: check calling rules that are in force not judged, or
// advising a config its tool refuses.
func TestAConfigInTOMLIsReadAsTOML(t *testing.T) {
	t.Parallel()
	const placed = ".gragas/presets/x/x.toml"
	line := plugin.AddLine{File: ".x.toml", At: "/extend/path", Form: plugin.LineFormString, Target: placed}
	// A stand-in reader: the core links no TOML library.
	read := map[string]map[string]any{
		"added":   {"extend": map[string]any{"path": placed}},
		"default": {"extend": map[string]any{"useDefault": true}},
		"off":     {"extend": map[string]any{"useDefault": false}},
		"neither": {"title": "a"},
		// the tool folds the case of every key
		"folded default": {"extend": map[string]any{"usedefault": true}},
		"raised default": {"Extend": map[string]any{"UseDefault": true}},
		"raised path":    {"Extend": map[string]any{"Path": placed}},
	}
	for name, c := range map[string]struct {
		findings, rows int
		says           string
	}{
		"added":          {0, 0, ""},
		"default":        {0, 0, ""},
		"folded default": {0, 0, ""},
		"raised default": {0, 0, ""},
		"raised path":    {0, 0, ""},
		"off":            {1, 0, "add " + placed},
		"neither":        {1, 0, "add " + placed},
		"broken":         {0, 1, "could not be read: no TOML"},
	} {
		repo := fstest.MapFS{placed: {}, ".x.toml": {Data: []byte(name)}}
		check := placedCheck{
			ask: ProjectAsk{TOML: func(data []byte) (map[string]any, error) {
				if doc, ok := read[string(data)]; ok {
					return doc, nil
				}
				return nil, errors.New("no TOML")
			}},
			lines:   map[string][]plugin.AddLine{"x": {line}},
			sources: []audit.Source{{Tool: "x", Files: []string{".x.toml"}}},
			rulesOf: func(string) (int, []model.RuleID) { return 1, []model.RuleID{"a"} },
			tracked: trackedIn(repo),
			built:   map[string][]project.PlaceFile{"x": {{Tool: "x", Name: "x.toml"}}},
		}
		check.judgeLines(repo, nil, "x")
		said := ""
		for _, f := range check.out.Findings {
			said += f.Msg
		}
		for _, r := range check.out.NotChecked {
			said += r.Msg
		}
		if len(check.out.Findings) != c.findings || len(check.out.NotChecked) != c.rows || !strings.Contains(said, c.says) {
			t.Errorf("%s: findings %v, rows %v", name, check.out.Findings, check.out.NotChecked)
		}
	}
}
