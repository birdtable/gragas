package plugin_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestHolesAnswersEachPlaceholderInOrder: every placeholder, as often as it
// stands, and a text of none answers none.
func TestHolesAnswersEachPlaceholderInOrder(t *testing.T) {
	t.Parallel()
	got, err := plugin.Holes("{source}@{version} and {source}", plugin.HoleSource, plugin.HoleVersion)
	if err != nil || !slices.Equal(got, []string{"source", "version", "source"}) {
		t.Errorf("Holes = %q, %v; want source, version, source", got, err)
	}
	if got, err := plugin.Holes("plain", plugin.HoleFile); err != nil || len(got) != 0 {
		t.Errorf("Holes of plain text = %q, %v; want none", got, err)
	}
}

// TestHolesRefusesABraceThatIsNoPlaceholder: a name not allowed, an empty
// brace, one never closed and a stray closing one are refused at the byte
// they stand at.
func TestHolesRefusesABraceThatIsNoPlaceholder(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ text, said string }{
		{"--config={source}", "the { at byte 9 opens no placeholder of {file}"},
		{"{}", "the { at byte 0 opens no placeholder"},
		{"x{file", "the { at byte 1 opens no placeholder"},
		{"{file}}", "a } at byte 6 closes no placeholder"},
		{"{{file}}", "the { at byte 0 opens no placeholder"},
		{"{fi\x1ble}", `\x1b`},
	} {
		if _, err := plugin.Holes(c.text, plugin.HoleFile); err == nil || !strings.Contains(err.Error(), c.said) {
			t.Errorf("Holes(%q) = %v, want refused saying %q", c.text, err, c.said)
		}
	}
	if _, err := plugin.Holes("{file}"); err == nil || !strings.Contains(err.Error(), "of none") {
		t.Errorf("Holes with no names = %v, want refused naming none", err)
	}
}

// TestFillWritesEachValueWhereItsPlaceholderStands: values are written as
// they are, braces in a value too, and a placeholder of no value is refused.
func TestFillWritesEachValueWhereItsPlaceholderStands(t *testing.T) {
	t.Parallel()
	got, err := plugin.Fill("// off {entry} -- waiver {waiver}", map[string]string{"entry": "no-{x}", "waiver": "w-3"})
	if err != nil || got != "// off no-{x} -- waiver w-3" {
		t.Errorf("Fill = %q, %v", got, err)
	}
	if got, err := plugin.Fill("{entry} {waiver}", map[string]string{"waiver": "w-3"}); err == nil || got != "" {
		t.Errorf("Fill without entry = %q, %v; want refused", got, err)
	}
}
