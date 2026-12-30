package root

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestValidateAnswersTheStoresRefusalOfTheTablesAsAFinding: the working
// folder's table files go to the store through kitSession.Validate, and a
// rulebook the store refuses is a finding of the run.
// Risk: the call is dropped from validate and a rulebook the store refuses
// passes.
func TestValidateAnswersTheStoresRefusalOfTheTablesAsAFinding(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedStore(porttest.StoreSeed{Refuses: errors.New("a binding sets an option no binding declares")})
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json")
	files := bookTables("", statedBook())
	w.Seed(".", files)
	w.ReadTables(coreapi.LoadQueries())
	ports := w.Ports()
	ports.History = NoHistory{}
	k := kitSession{&session{p: Process{World: ports, Remote: NoGitRemote, Medium: NoGitMedium}}}
	got, err := k.Validate(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Findings {
		if strings.Contains(f.Msg, "no binding declares") {
			return
		}
	}
	t.Errorf("no finding carries the store's refusal: %+v", got.Findings)
}
