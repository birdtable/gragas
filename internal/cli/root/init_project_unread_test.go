package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestInitWithNoPartsSaysWhyTheReleaseWasNotRead: where init names the parts
// itself and the release cannot be read, it ends on that reason and does not ask
// for --parts.
func TestInitWithNoPartsSaysWhyTheReleaseWasNotRead(t *testing.T) {
	t.Parallel()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "9.9.9")
	code := j.run()
	said := j.told() + sayOf(j)
	if code != exit.Usage || strings.Contains(said, "name at least one part") || !strings.Contains(said, "9.9.9") {
		t.Errorf("exit %d, want the reason release 9.9.9 was not read and no ask for --parts\n%s", code, said)
	}
}
