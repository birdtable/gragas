package journeys

import (
	"strings"
	"testing"
)

// TestCheckNamesARefusedPlaceAndStillHoldsAPlacedFile: a pin that names a
// place the release has not is a finding, and the placed file of a tool that
// fills from no place is held all the same. Risk: one wrong name in the pin
// lets every placed file be changed unseen.
func TestCheckNamesARefusedPlaceAndStillHoldsAPlacedFile(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	built := source.release(t, "")
	dir := newFolder(t)
	ends(t, "init --apply", run(t, dir, env, append(source.initArgs(built), "--apply")...), 0, "done")
	const pin = ".gragas/pin.json"
	write(t, dir, pin, replaced(t, read(t, dir, pin), `"publishers":`, `"places":{"made-up":["zorb"]},"publishers":`, 1))
	write(t, dir, placedPreset, read(t, dir, placedPreset)+"a line of the team's own\n")
	r := run(t, dir, env, "check")
	// the placed tool has no approved plugin here, so the run is not ready
	ends(t, "check", r, 4, "refuses the places", "made-up", placedPreset, "golangci-lint: no reader is held for this tool")
	if strings.Contains(r.stdout+r.stderr, "zorb") {
		t.Errorf("check says a value of the pin's places:\n%s%s", r.stdout, r.stderr)
	}
}
