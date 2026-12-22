package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttesting "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheSchemaIsSaidWithTheListsNamesHidden: the name typed is said back with
// the list's names hidden, as it is with no list, and not at all when the list
// cannot be read. A table that is there is answered whatever the list holds.
// Risk: a listed name is said, or a list that cannot be read hides nothing.
// Planted: the usage left as it is under a list (the listed row red), and under
// a list that cannot be read (that row red).
func TestTheSchemaIsSaidWithTheListsNamesHidden(t *testing.T) {
	t.Parallel()
	w := porttesting.NewWorld(t)
	w.SeedOutside("/names", "zorbquux\n")
	w.SeedRefused("/bad", porttesting.Refused{Why: "another account can write it", Fix: "chmod 600"})
	owned := w.Ports().Owned
	for name, c := range map[string]struct{ list, want string }{
		"no list":                    {"", `there is no table "zorbquux_rules"`},
		"a list":                     {"/names", `there is no table "<name>_rules"`},
		"a list that cannot be read": {"/bad", "there is no table of that name"},
	} {
		got := coreapi.MaskedSchema(owned, c.list, "zorbquux_rules")
		if got.Usage != c.want || len(got.Known) == 0 {
			t.Errorf("%s: usage = %q with %d names, want %q and the tables there are", name, got.Usage, len(got.Known), c.want)
		}
		if got = coreapi.MaskedSchema(owned, c.list, "rules"); got.Usage != "" || len(got.Tables) != 1 || strings.Contains(got.Tables[0].Comment, "<name>") {
			t.Errorf("%s: rules = %+v, want the table", name, got)
		}
	}
}
