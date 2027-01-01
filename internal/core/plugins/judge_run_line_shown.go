package plugins

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

const shownWord = "{" + plugin.HoleShown + "}"

// judgeRunLineShown holds wiring.run_line_shown and the feature run-line-shown
// to each other, {shown} to once in that line, outside a substitution, and to
// no other line. judgeRunTable holds its {build} and {table}.
func judgeRunLineShown(m plugin.Tool) error {
	var line *string
	if w := m.Wiring; w != nil {
		line = w.RunLineShown
		others := []struct {
			at   string
			line *string
		}{{"/wiring/run_line", w.RunLine}, {"/wiring/run_line_all", w.RunLineAll}, {"/wiring/run_line_config", w.RunLineConfig}}
		if b := w.Baseline; b != nil {
			others = append(others, struct {
				at   string
				line *string
			}{"/wiring/baseline/command", b.Command})
		}
		for _, o := range others {
			if o.line != nil && strings.Contains(*o.line, shownWord) {
				return &ManifestError{Path: o.at, Why: "only run_line_shown takes " + shownWord}
			}
		}
	}
	need := slices.Index(m.Needs, plugin.FeatureRunLineShown)
	feature := plugin.Shown(plugin.FeatureRunLineShown)
	const at = "/wiring/run_line_shown"
	switch {
	case line == nil && need < 0:
		return nil
	case line == nil:
		return &ManifestError{Path: fmt.Sprintf("/needs/%d", need), Why: fmt.Sprintf("needs names %s and the manifest holds no wiring.run_line_shown: a feature is needed only by a manifest that uses it", feature)}
	case need < 0:
		return &ManifestError{Path: at, Why: fmt.Sprintf("wiring holds run_line_shown and needs does not name %s", feature)}
	case strings.Count(*line, shownWord) != 1:
		return &ManifestError{Path: at, Why: "run_line_shown holds " + shownWord + " once, where gragas fills the second file's path"}
	case substitutes(*line, shownWord):
		return &ManifestError{Path: at, Why: shownWord + " stands outside $( )"}
	}
	return nil
}

// substitutes says whether word stands inside a $( ) of line; the schema's form
// nests none.
func substitutes(line, word string) bool {
	for _, after := range strings.Split(line, "$(")[1:] {
		inside, _, _ := strings.Cut(after, ")")
		if strings.Contains(inside, word) {
			return true
		}
	}
	return false
}
