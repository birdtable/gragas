package tool_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAPatternsRefusalHoldsNoPartOfAHiddenText: a refusal that quotes the
// group of a grant's version_pattern, which is no release, quotes it of what
// Config.Say makes of the whole output.
//
// Risk: a part of a listed name, or a login, is printed with the group.
func TestAPatternsRefusalHoldsNoPartOfAHiddenText(t *testing.T) {
	t.Parallel()
	hidden := regexp.MustCompile(`quux\s+vexel|zq12pw@\S+`)
	say := func(text string) string { return hidden.ReplaceAllString(text, "<hidden>") }
	for name, printed := range map[string]string{
		"a name of two words": "lint-a version=1.3.0-quux vexel\n",
		"a login":             "lint-a version=1.3.0+zq12pw@host.example\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := private(t)
			prog := program(t, private(t)+"/lint-a", printing(printed, 0))
			tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.3.0": prog}}, Path: pathFolder(), Lang: "C", VersionWait: versionWait, Say: say})
			_, err := tool.LocateGrant(tl, t.Context(), model.Root(root), withPattern(foundGrant(), `version=(\S+)`), "lint-a", false)
			if !errors.Is(err, port.ErrRefused) {
				t.Fatalf("LocateGrant = %v; want refused", err)
			}
			if got := err.Error(); !strings.Contains(got, "which is no release") || strings.Contains(got, "quux") || strings.Contains(got, "zq12") {
				t.Errorf("it says:\n%s", got)
			}
		})
	}
}

// TestAVersionRefusalHoldsNoPartOfAHiddenText: a version run's refusal that
// says a version the program printed says what Config.Say makes of the whole
// output, so a text it hides is not shown.
//
// Risk: a part of a listed name, or a login, is printed with the version.
func TestAVersionRefusalHoldsNoPartOfAHiddenText(t *testing.T) {
	t.Parallel()
	hidden := regexp.MustCompile(`quux\s+vexel|zq12pw@\S+`)
	say := func(text string) string { return hidden.ReplaceAllString(text, "<hidden>") }
	for name, printed := range map[string]string{
		"a name over two lines": "lint-a 1.2.3-quux\nvexel\n",
		"a name of two words":   "lint-a 1.2.3-quux vexel\n",
		"a login":               "lint-a 1.2.3+zq12pw@host.example\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := private(t)
			prog := program(t, private(t)+"/lint-a", printing(printed, 0))
			tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": prog}}, Path: pathFolder(), Lang: "C", VersionWait: versionWait, Say: say})
			_, err := tl.Bind(t.Context(), stepScope(t, root, false))
			if !errors.Is(err, port.ErrRefused) {
				t.Fatalf("Bind = %v; want refused", err)
			}
			if got := err.Error(); !strings.Contains(got, "holds more after the patch") || strings.Contains(got, "quux") || strings.Contains(got, "zq12") {
				t.Errorf("it says:\n%s", got)
			}
		})
	}
}
