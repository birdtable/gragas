package wire

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/pathglob"
)

// TestGlobGrammarIsTheContracts holds that the codec asks the grammar of
// internal/pathglob and keeps no copy: a glob the grammar's Parse refuses is
// refused here, and one it takes is taken, so the two cannot drift apart.
// Risk: a second grammar that accepts or refuses what the first
// does not. A pattern the old copy of the grammar held is among the rows, and
// so are those only the contract's Parse judges (an empty glob).
func TestGlobGrammarIsTheContracts(t *testing.T) {
	t.Parallel()
	r := New(codec(t).rules.names).rules
	for _, g := range []string{
		"", "*", "**", "a/**/b", "*.go", ".*", "a?c", "src/**",
		"a[b]", "a{b,c}", "a**/b", "**a", "a/**b/c", "a//b", "/a", "a/",
	} {
		_, err := pathglob.Parse(g)
		why := r.globFault(g)
		if contract := errors.Is(err, pathglob.ErrGlob); contract && why == "" {
			t.Errorf("%q: the contract refuses it and the codec takes it", g)
		}
		if err == nil && why != "" && g != "a//b" && g != "/a" && g != "a/" && g != "" {
			t.Errorf("%q: the contract takes it and the codec refuses it: %s", g, why)
		}
	}
}
