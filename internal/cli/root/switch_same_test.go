package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/port"
)

// TestAnAddressGivenAsSameIsRefusedAsAnAddress: an address with a login, given
// to --same with no =, ends switch in the words for a typed address and not in
// those for a half pair, before a plan, and is not shown.
//
// Risk: the refusal of the pair's form comes first, and the person is not told
// that what was typed holds an address.
func TestAnAddressGivenAsSameIsRefusedAsAnAddress(t *testing.T) {
	t.Parallel()
	args := []string{"switch", "globex", "2.0.0", "--from", "https://example.test/globex.git", "--content-hash", "t2:" + strings.Repeat("0", 64)}
	for name, login := range map[string]string{"with a scheme": typedLogin, "with no scheme": bareLogin} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := newJournal(t, nil, slices.Concat(args, []string{"--same", login})...)
			j.p.History = func(string) (port.History, error) {
				t.Error("the run went on to its plan")
				return j.p.World.History, nil
			}
			code := j.run()
			all := j.told() + sayOf(j)
			if code != exit.Usage || !strings.Contains(all, "so it is not shown") || !strings.Contains(all, "gragas help switch") {
				t.Errorf("exit %d, want a usage error that says an address is not shown:\n%s", code, all)
			}
			if strings.Contains(all, typedPassword) {
				t.Errorf("the run says the address:\n%s", all)
			}
		})
	}
}
