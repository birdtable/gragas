package plugins_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// The refusal of a preset's answer holds its paths as they were sent: it is
// escaped once, where it is shown, and a listed name is masked before that.
func TestAPresetsRefusalHoldsItsPathsUnescaped(t *testing.T) {
	t.Parallel()
	const want, got = "a\n\u200bwant", "a\n\u200bgot"
	m := plugin.Tool{Preset: &plugin.ManifestPreset{Path: want}}
	err := plugins.JudgePreset(m, plugin.PresetResponse{Files: []plugin.PresetFile{{Path: got}}})
	answer, ok := errors.AsType[*plugin.AnswerError](err)
	if !ok || !strings.Contains(answer.Why, want) || !strings.Contains(answer.Why, got) {
		t.Errorf("%v: want an AnswerError whose Why holds %q and %q as sent", err, want, got)
	}
}
