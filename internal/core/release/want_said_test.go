package release_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

// TestAWantIsSaidBeforeItIsCut: the message of a want that is not one names
// its source with the given words hidden first, so a name of several words
// that stands across the cut is found whole, and with nothing to say it by the
// message is as it is. Under a list that cannot be read no word of it is said.
// Risk: a listed name is shown in part.
func TestAWantIsSaidBeforeItIsCut(t *testing.T) {
	t.Parallel()
	pad := strings.Repeat("x", 72) + " "
	want := release.Want{Source: pad + "zorb quux", Version: "none"}
	for _, c := range []struct {
		say   func(string) string
		holds string
	}{
		{nil, pad + "zorb..."},
		{func(s string) string { return strings.ReplaceAll(s, "zorb quux", "<name>") }, pad + "<name>"},
		{func(string) string { return "(not shown: the names list cannot be read)" }, "(not shown: the names list cannot be read)"},
	} {
		want.Say = c.say
		if err := release.WantForm(want); err == nil || !strings.Contains(err.Error(), c.holds) || c.say != nil && strings.Contains(err.Error(), "zorb") {
			t.Errorf("want %q in %v", c.holds, err)
		}
	}
}

// TestARefusalOfAReleaseNotMadeIsSaidAgain: a refusal that says who makes the
// release first is said again with the mask laid on its words, and keeps the
// words that follow. Risk: a listed name is shown in part.
func TestARefusalOfAReleaseNotMadeIsSaidAgain(t *testing.T) {
	t.Parallel()
	_, err := release.ParseTagMessage(strings.Repeat("x", 72) + " zorb quux\n")
	r, ok := errors.AsType[*release.Refused](err)
	if !ok {
		t.Fatalf("got %v", err)
	}
	got, whole := r.Masked(func(s string) string { return strings.ReplaceAll(s, "zorb quux", "<name>") })
	if !whole || strings.Contains(got, "zorb") || !strings.Contains(got, release.MadeFirst) || !strings.HasSuffix(got, "from the owner") {
		t.Errorf("said again %v: %q", whole, got)
	}
}
