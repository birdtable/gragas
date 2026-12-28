package journeys

import "testing"

// TestTagsAreAddedToThePinAndOnlyDeclaredOnes: tags add refuses a tag the
// rulebook does not declare, tags remove of one the pin does not hold ends done,
// and neither writes. cmd/gragas holds the change the command writes.
// Planted failure: an unknown tag is planned.
func TestTagsAreAddedToThePinAndOnlyDeclaredOnes(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepo(t, "gate")
	ends(t, "tags add", run(t, dir, env, "tags", "add", "no:such"), 5, "declares no tag no:such")
	ends(t, "tags remove", run(t, dir, env, "tags", "remove", "part:go"), 5, "names no part")
	if got := read(t, dir, ".gragas/pin.json"); got != bookPin {
		t.Errorf("a run without --apply wrote the pin: %q", got)
	}
}
