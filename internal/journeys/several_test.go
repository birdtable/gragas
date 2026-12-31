package journeys

import (
	"regexp"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// emptyFolder is the empty folder of a run as a screen names it, another each run.
var emptyFolder = regexp.MustCompile(`\/\S+/001`)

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
