package model_test

import (
	"net/url"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// The route is one escaped segment after the address as written, and an
// address with a hash of its own, or none, gives no link.
func TestTheExplorersLinkIsItsAddressAndTheRulesRoute(t *testing.T) {
	t.Parallel()
	for i := range 256 {
		id := "go." + string([]byte{byte(i)})
		if got, want := model.ExplorerLink("https://x/e", model.RuleID(id)), "https://x/e#/rules/"+url.PathEscape(id); got != want {
			t.Errorf("byte %d: %q, want %q", i, got, want)
		}
	}
	for _, base := range []string{"", "https://x/#", "https://x/#/app"} {
		if got := model.ExplorerLink(base, "go.errors.1"); got != "" {
			t.Errorf("%q gives %q, want no link", base, got)
		}
	}
}
