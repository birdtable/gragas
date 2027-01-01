package journeys

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// emptyFolder is the empty folder of a run as a screen names it, another each run.
var emptyFolder = regexp.MustCompile(`(?:[A-Za-z]:)?/\S+/001`)

// TestAMoveOfOneOfSeveralRulebooksOutsideAProject: upgrade, plan and switch given
// the rulebook of the pin to move, in a folder with no project, say what they
// lack and write nothing. Risk: a flag the command takes and no screen shows.
func TestAMoveOfOneOfSeveralRulebooksOutsideAProject(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		code int
		args []string
	}{
		"upgrade-several-no-project": {4, []string{"upgrade", "--rulebook", "demo"}},
		"upgrade-unread-no-project":  {4, []string{"upgrade", "--unread", "demo"}},
		"plan-several-no-project":    {4, []string{"plan", "--rulebook", "demo"}},
		"switch-several-no-project": {4, []string{"switch", "other", "1.0.0", "--rulebook", "demo", "--from", "https://example.test/other.git",
			"--content-hash", "t2:0000000000000000000000000000000000000000000000000000000000000000"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env, _ := folders(t)
			settings, _ := settingsFile(t, settingsText(t, map[string]any{"programs": map[string]string{"git": journeyGit(t)}}))
			env["GRAGAS_CONFIG"], env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = settings, "80", ""
			dir := newFolder(t)
			r := run(t, dir, env, c.args...)
			if r.code != c.code {
				t.Errorf("exit %d, want %d\n%s%s", r.code, c.code, r.stdout, r.stderr)
			}
			uitest.Golden(t, name+"-80", emptyFolder.ReplaceAllString(transcript(c.args, r), "<folder>"))
		})
	}
}

// TestAWronglyWrittenAnswerBetweenRulebooksIsSaid: init, upgrade and switch
// given an order of rulebooks and a --choose that names no rule say how the
// line is written. Risk: a flag the command takes and no screen shows.
func TestAWronglyWrittenAnswerBetweenRulebooksIsSaid(t *testing.T) {
	t.Parallel()
	answers := []string{"--prefer", "demo", "--choose", "demo"}
	for name, args := range map[string][]string{
		"init-answer-written-wrong":    {"init", "--kind", "project"},
		"upgrade-answer-written-wrong": {"upgrade"},
		"switch-answer-written-wrong": {"switch", "other", "1.0.0", "--from", "https://example.test/other.git",
			"--content-hash", "t2:0000000000000000000000000000000000000000000000000000000000000000"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env, _ := folders(t)
			settings, _ := settingsFile(t, settingsText(t, map[string]any{"programs": map[string]string{"git": journeyGit(t)}}))
			env["GRAGAS_CONFIG"], env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = settings, "80", ""
			dir := newFolder(t)
			line := append(slices.Clone(args), answers...)
			r := run(t, dir, env, line...)
			if !strings.Contains(r.stdout+r.stderr, "is not <rulebook>:<rule>") {
				t.Errorf("exit %d, want the line's form said\n%s%s", r.code, r.stdout, r.stderr)
			}
			uitest.Golden(t, name+"-80", emptyFolder.ReplaceAllString(transcript(line, r), "<folder>"))
		})
	}
}
