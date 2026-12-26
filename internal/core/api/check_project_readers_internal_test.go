package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUnconfirmedReleaseSaysNoLogin: why a source did not confirm a release is
// git's own words, which can hold the source's address with a login in it. The
// login is hidden before the reason is laid into any sentence, and the release
// stays one that is not fetched.
//
// Risk: a check's log shows a token. Planted: the reason said as it came.
func TestAnUnconfirmedReleaseSaysNoLogin(t *testing.T) {
	t.Parallel()
	err := &unconfirmed{err: port.ErrNotFetched, say: SayBeforeCut(porttest.NewWorld(t).Ports().Owned, ""),
		why: errors.New("fatal: unable to access 'https://someone:pa55word@example.com/book.git'")}
	if said := err.Error(); strings.Contains(said, "pa55word") || !strings.Contains(said, "unable to access") || !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("the release is said as %q; want why, with no login, and the release not fetched", said)
	}
}
