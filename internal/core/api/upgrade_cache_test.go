package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// unreadMedium answers Held and Release with an error of each.
type unreadMedium struct {
	port.Medium
	held, release error
}

func (m unreadMedium) Held(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, m.held
}

func (m unreadMedium) Release(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, m.release
}

// TestAnUpgradeSaysWhatIsToBeMendedForAReleaseNotRead: a copy the releases
// cache holds that cannot be read is made readable there, a source in no form
// this machine fetches from is corrected in the pin's file, and a fetch that
// failed leaves the source to be made readable. A run that was canceled says
// so. Planted failures: the source blamed for the cache's copy; a source that
// nothing makes readable told to be made readable.
func TestAnUpgradeSaysWhatIsToBeMendedForAReleaseNotRead(t *testing.T) {
	t.Parallel()
	unread := errors.New("no leave to read")
	form := fmt.Errorf("%w: %s", port.ErrSourceForm, "none")
	absent := fmt.Errorf("%w: not yet", port.ErrNotFetched)
	l := upgradePin("1.2.0")
	source := "make " + release.Shown(l.Pin.Source) + " readable from here " + againLine
	correct := "correct source in " + l.PinPath + ", " + againLine
	for name, c := range map[string]struct {
		held, release error
		hint          string
	}{
		"the cache's copy":                {held: unread, hint: cacheReach},
		"a source in no form, held":       {held: form, hint: correct},
		"a source not read, held":         {held: fmt.Errorf("%w: %s", port.ErrSourceUnread, "none"), hint: source},
		"a fetch that failed":             {held: absent, release: unread, hint: source},
		"a source in no form, at a fetch": {held: absent, release: form, hint: correct},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := upgradeRead{p: port.Ports{Medium: unreadMedium{held: c.held, release: c.release}}, l: l, ask: ProjectAsk{Releases: Releases{Cache: "/cache"}}}
			pin := pinned{role: "parent", rulebook: "acme", version: "1.2.0", source: l.Pin.Source, hash: "t2:" + strings.Repeat("0", 64), field: "the pin"}
			_, err := r.fetched(t.Context(), pin, "", readPinned)
			stop, ok := errors.AsType[*upgradeStop](err)
			if !ok || stop.word != model.NotReady || stop.hint != c.hint {
				t.Fatalf("got %+v, want not ready with %q", err, c.hint)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := r.fetched(ctx, pin, "", readPinned); !errors.Is(err, context.Canceled) {
				t.Errorf("a canceled run says %v", err)
			}
		})
	}
}

// TestAnUpgradeFromASourceInNoFormSaysToCorrectIt: the listing of such a
// source names the pin's file, whatever the source's kind, and quotes nothing
// of the source in its way out. Planted failure: the source told to be made
// readable.
func TestAnUpgradeFromASourceInNoFormSaysToCorrectIt(t *testing.T) {
	t.Parallel()
	for name, from := range map[string]string{"a path of another system": "git.example:rules/book", "an ssh URL": "ssh://git@example.test"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := upgradePin("1.2.0")
			l.Pin.Source = from
			_, err := upgradeRead{p: port.Ports{Medium: unlistedMedium{err: fmt.Errorf("%w: none", port.ErrSourceForm)}}, l: l}.source(t.Context())
			stop, ok := errors.AsType[*upgradeStop](err)
			if want := "correct source in " + l.PinPath + ", " + againLine; !ok || stop.word != model.NotReady || stop.hint != want {
				t.Fatalf("got %+v, want not ready with %q", err, want)
			}
		})
	}
}
