package journeys

import (
	"maps"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fetchedFrom is the sentence of a plan that names the source. The screen is
// wrapped before the run's folder is masked, so the breaks round the source
// can move with the length of its path.
var fetchedFrom = regexp.MustCompile(`fetched\s+from\s+<source>\s+and\s+held\s+to\s+(t2:\S+),\s+which\s+its\s+tag\s+states`)

// joinedSource puts the golden's lines round a named source.
func joinedSource(shown string) string {
	return fetchedFrom.ReplaceAllString(shown, "fetched from\n  <source>\n  and held to\n  $1, which its\n  tag states")
}

// TestAFreshPlanShowsWhatGoesAndWritesNothing: the built binary in a project
// whose placed preset a person changed. preset and, over a next release,
// upgrade, each given --fresh off a terminal, name every line that goes, end
// with no yes given and leave the file as it was. It approves a plugin, so it
// runs on a CI runner alone. Risk: a person's lines replaced with no yes, or a
// plan that does not say which of them go.
func TestAFreshPlanShowsWhatGoesAndWritesNothing(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "80"
	source := newPlacingSource(t, env)
	first := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init --apply", run(t, dir, env, append(source.initGoArgs(first), "--apply")...), 0, "done")
	write(t, dir, filepath.FromSlash(placedPreset), read(t, dir, placedPreset)+"# a line of the team's own\n# and one more\n")

	// init replaces nothing there, and names the command that does
	ends(t, "init over a changed placed file", run(t, dir, env, "init", "--kind", "project"), 4, "already pinned", "gragas preset --fresh")

	// each plan is a test of its own, so one run shows every plan that is wrong
	shown := func(name string, args []string) {
		t.Run(name, func(t *testing.T) {
			before := filesBelow(t, dir)
			r := run(t, dir, env, args...)
			ends(t, name, r, 6, "a line of the team's own", "and one more",
				"nothing was changed: --fresh replaces a file only after a yes at a terminal")
			got := strings.ReplaceAll(scrub(transcript(args, r), dir), source.bare, "<source>")
			// a release's sums move with the day of the run
			goldenShown(t, name, releaseDay.ReplaceAllString(releaseSum.ReplaceAllString(joinedSource(got), "$1:<sum>"), "<day>"))
			if !maps.Equal(filesBelow(t, dir), before) {
				t.Fatalf("%s changed the project's files", name)
			}
		})
	}
	shown("preset-fresh-replaces-80", []string{"preset", "--fresh"})
	source.moveOn(t, "2.0.0")
	source.release(t, first.folder)
	shown("upgrade-fresh-replaces-80", []string{"upgrade", "--fresh"})
}
