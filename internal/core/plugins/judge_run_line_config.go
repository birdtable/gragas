package plugins

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

const configWord = "{" + plugin.HoleConfig + "}"

// judgeRunLineConfig holds wiring.run_line_config and the feature
// run-line-config to each other, the member to run_line and extends,
// {config} to once in that line, outside a substitution, and to no other line.
// judgeRunTable and judgeRunLineShown hold the other placeholders out of it.
func judgeRunLineConfig(m plugin.Tool) error {
	var line *string
	if w := m.Wiring; w != nil {
		line = w.RunLineConfig
		var recorded *string
		if b := w.Baseline; b != nil {
			recorded = b.Command
		}
		for _, o := range []struct {
			at   string
			line *string
		}{
			{"/wiring/baseline/command", recorded}, {"/wiring/run_line", w.RunLine},
			{"/wiring/run_line_all", w.RunLineAll}, {"/wiring/run_line_shown", w.RunLineShown},
		} {
			if o.line != nil && strings.Contains(*o.line, configWord) {
				return &ManifestError{Path: o.at, Why: "only run_line_config takes " + configWord}
			}
		}
	}
	need := slices.Index(m.Needs, plugin.FeatureRunLineConfig)
	feature := plugin.Shown(plugin.FeatureRunLineConfig)
	const at = "/wiring/run_line_config"
	switch {
	case line == nil && need < 0:
		return nil
	case line == nil:
		return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and the manifest holds no wiring.run_line_config: a feature is needed only by a manifest that uses it", feature)}
	case need < 0:
		return &ManifestError{Path: at, Why: fmt.Sprintf("wiring holds run_line_config and needs does not name %s", feature)}
	case m.Wiring.RunLine == nil:
		return &ManifestError{Path: at, Why: "run_line_config needs run_line: its lines follow the root's"}
	case !m.Extends:
		return &ManifestError{Path: at, Why: "run_line_config needs extends: true: a tool that can't take the placed file in is pointed at it by its line, which a package's own config would replace"}
	case strings.Count(*line, configWord) != 1:
		return &ManifestError{Path: at, Why: "run_line_config holds " + configWord + " once, where gragas fills the config's path"}
	case substitutes(*line, configWord):
		return &ManifestError{Path: at, Why: configWord + " stands outside $( )"}
	}
	return nil
}
