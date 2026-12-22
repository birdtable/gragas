package journeys

import (
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// TestCheckBelowAPinNamesALinkedFolder: the built binary, run in a project
// that holds a link to one of its folders, says that nothing is checked by a
// path through it. Risk: files a build reads through the link pass in silence.
func TestCheckBelowAPinNamesALinkedFolder(t *testing.T) {
	t.Parallel()
	dir := projectRepo(t, "gate")
	testenv.Link(t, "book", filepath.Join(dir, "linked"))
	r := run(t, dir, ruleEnv(t), "check")
	if got := flat(r.stdout + r.stderr); !strings.Contains(got, "links: linked is a link to a folder") {
		t.Errorf("check does not name the linked folder: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}
