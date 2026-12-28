package journeys

import (
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// writingRun is the closing line of a run that wrote, whose id is new each
// time.
var writingRun = regexp.MustCompile(`written, run [0-9a-f]{16}`)

// serviceBook is projectBook with one kind declared, a tag bookPin does not
// hold.
func serviceBook() map[string]string {
	book := projectBook()
	book["structure.yaml"] = strings.Replace(book["structure.yaml"], "kinds: []\n",
		"kinds:\n  - slug: service\n    name: Service\n", 1)
	return book
}

// TestTheTagsTranscripts: the tags command and each of its two, as a dry run
// and with --apply, at 80 columns in one project that adds a tag and takes it
// out again, each held by a golden. Risk: a plan or its closing words change
// shape with no golden to show it.
func TestTheTagsTranscripts(t *testing.T) {
	t.Parallel()
	dir := projectRepoOf(t, serviceBook(), bookPin, "gate")
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"tags-80", []string{"tags"}},
		{"tags-add-80", []string{"tags", "add", "kind:service"}},
		{"tags-add-apply-80", []string{"tags", "add", "kind:service", "--apply"}},
		{"tags-remove-80", []string{"tags", "remove", "kind:service"}},
		{"tags-remove-apply-80", []string{"tags", "remove", "kind:service", "--apply"}},
	} {
		got := scrub(transcript(tc.args, run(t, dir, env, tc.args...)), dir)
		uitest.Golden(t, tc.name, writingRun.ReplaceAllString(got, "written, run <run>"))
	}
}

// TestTagsAreAddedToThePinAndOnlyDeclaredOnes: tags add refuses a tag the
// rulebook does not declare, tags remove of the pin's last part is refused, and
// neither writes. cmd/gragas holds the change the command writes.
// Planted failure: an unknown tag is planned.
func TestTagsAreAddedToThePinAndOnlyDeclaredOnes(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepo(t, "gate")
	ends(t, "tags add", run(t, dir, env, "tags", "add", "no:such"), 5, "declares no tag no:such")
	ends(t, "tags remove", run(t, dir, env, "tags", "remove", "part:go"), 5, "names no part")
	if got := read(t, dir, ".gragas/pin.json"); got != bookPin {
		t.Errorf("a refused run wrote the pin: %q", got)
	}
}
