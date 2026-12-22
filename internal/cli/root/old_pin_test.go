package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// What a run over oldPinFile says, and the line it ends on.
const (
	oldPinFile = "rulebook: demo\nsource: https://example.test/demo.git\nversion: 1.0.0\ncontent_hash: t2:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\nparts: [core]\nformat: 3\n"
	oldPinSays = "take it out, and lock.yaml and state.yaml beside it"
	oldPinLine = "gragas init --kind project --rulebook demo --from https://example.test/demo.git --parts core"
)

// endsOverAPin runs args in a project whose one pin is the file named, and
// answers what the run says and the lines it ends on. It fails t unless the
// run ends not ready and leaves the pin as it was.
func endsOverAPin(t *testing.T, name, pin string, args ...string) (says string, next []string) {
	t.Helper()
	j := newJournal(t, map[string]string{".git": "gitdir: x\n", name: pin}, args...)
	j.sc.out.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
	j.p.History = func(string) (port.History, error) { return j.p.World.History, nil }
	if code := j.run(); code != exit.NotReady || j.sc.closing() != model.NotReady {
		t.Errorf("%v over %s: exit %d, word %q; want not ready\n%s", args, name, code, j.sc.closing(), sayOf(j))
	}
	if got, ok := j.sc.out.File(j.root, name); !ok || string(got) != pin {
		t.Errorf("%v changed %s to %q", args, name, got)
	}
	for _, s := range j.sc.out.Shown {
		for _, b := range s.Blocks() {
			if c, ok := b.(model.Closing); ok {
				next = c.Next()
			}
		}
	}
	return sayOf(j), next
}

// TestInitOverAYAMLPinEndsOnTheLineThatSetsTheProjectUpAgain: with no flag,
// and with the line itself while the pin still lies there, init says what
// check says of the pin; over a pin in JSON it says the folder is pinned.
// Risk: a person moved on from gragas 0.1 is told the project is set up.
func TestInitOverAYAMLPinEndsOnTheLineThatSetsTheProjectUpAgain(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"init"}, strings.Fields(oldPinLine)[1:]} {
		if says, next := endsOverAPin(t, oldPinPath, oldPinFile, args...); !strings.Contains(says, oldPinSays) || !slices.Equal(next, []string{oldPinLine}) {
			t.Errorf("%v ends on %q, want %q\n%s", args, next, oldPinLine, says)
		}
	}
	if says, next := endsOverAPin(t, pinPath, "x", "init"); !strings.Contains(says, "already pinned") || !slices.Equal(next, []string{"gragas status"}) {
		t.Errorf("init over a pin in JSON ends on %q, want gragas status\n%s", next, says)
	}
}

// TestUpgradeOverAYAMLPinEndsOnTheLineThatSetsTheProjectUpAgain. Risk: a
// person moved on from gragas 0.1 is sent to validate, which reads no project.
func TestUpgradeOverAYAMLPinEndsOnTheLineThatSetsTheProjectUpAgain(t *testing.T) {
	t.Parallel()
	if says, next := endsOverAPin(t, oldPinPath, oldPinFile, "upgrade"); !strings.Contains(says, oldPinSays) || !slices.Equal(next, []string{oldPinLine}) {
		t.Errorf("upgrade ends on %q, want %q\n%s", next, oldPinLine, says)
	}
}
