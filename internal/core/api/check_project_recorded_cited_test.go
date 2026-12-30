package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// TestARecordedRunIsHeldToEachFileItsRecordNames checks a run whose record names a file with its digest. Risk: a run is
// held to the digest it says itself, or to a file of the work tree nobody committed.
func TestARecordedRunIsHeldToEachFileItsRecordNames(t *testing.T) {
	t.Parallel()
	const routes, held, other = "api/routes.txt", "GET /notes\n", "PUT /notes\n"
	named := func(of string) recordedCase {
		return recordedCase{at: model.RunPush, judge: "hidden-refused", items: []string{
			`{"item":"catalogue","path":"` + routes + `","digest":"` + digest.Prefixed([]byte(of)) + `","routes":["GET /notes"],"public":[]}`,
			`{"item":"refusals","statuses":["403"]}`,
			`{"item":"shown-action","action":"list","status":200}`,
			`{"item":"hidden-action","action":"list","method":"GET","route":"/notes","status":403}`,
		}, index: map[string]string{routes: held}, beside: map[string]string{routes: other}}
	}
	gone, linked := named(held), named(held)
	gone.index = nil
	linked.index, linked.links = nil, map[string]string{routes: "a.go"}
	for name, c := range map[string]struct {
		in    recordedCase
		state model.RecordedState
	}{
		"the file HEAD holds":   {named(held), model.RecordedIsShown},
		"the work tree's":       {named(other), model.RecordedIsRefused},
		"another digest":        {named("old\n"), model.RecordedIsRefused},
		"a file HEAD lacks":     {gone, model.RecordedIsRefused},
		"a file that is a link": {linked, model.RecordedIsRefused},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := c.in.check(t)
			refused := c.state == model.RecordedIsRefused
			if len(got.Recorded) != 1 || got.Recorded[0].State != c.state ||
				strings.Contains(everyWord(t, got), "the digest is not the file's") != refused {
				t.Errorf("rows %+v, want one that is %s", got.Recorded, c.state)
			}
		})
	}
}
