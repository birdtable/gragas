package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// fetchPins are pins fetch refuses that quote the made-up name: each word a
// pin's reader quotes, a release with another hash than the lock's and a
// tag that names another rulebook.
func fetchPins(t *testing.T) map[string]string {
	t.Helper()
	pins := refusedPins(t, hiddenName)
	for _, where := range []string{"another hash", "a tag naming another rulebook"} {
		pin, err := project.RenderPin(model.Pin{Rulebook: madeUpName, Source: explainSource, Version: "0.9.0", Tags: model.DeclaredTags([]string{"go"}, nil), Format: 1})
		if err != nil {
			t.Fatal(err)
		}
		pins[where] = string(pin)
	}
	return pins
}

// lockAnotherHash has the lock of e hold another fingerprint than its release.
func lockAnotherHash(e *explained) {
	const lockFile = ".gragas/lock.json"
	e.files[lockFile] = strings.ReplaceAll(e.files[lockFile], porttest.TreeSum(e.release), aHash)
}

// TestARefusedFetchHidesAListedName: fetch, planned or applied, says no name
// of the list in a refusal, and with a list that cannot be read it ends not
// ready before it fetches anything. Risk: a pin's word reaches the screen.
func TestARefusedFetchHidesAListedName(t *testing.T) {
	t.Parallel()
	const pinFile, state = ".gragas/pin.json", ".gragas/state.json"
	for where, pin := range fetchPins(t) {
		for list, content := range map[string]string{"the list": madeUpHash(), "a list that cannot be read": "re:(\n"} {
			for _, apply := range []bool{false, true} {
				e := explainWorld(t, nil)
				e.SeedTag(explainSource, parentTag, strings.Repeat("1", 40), porttest.TagMessage("another", "0.9.0", porttest.TreeSum(e.release)))
				e.files[pinFile] = pin
				if where == "another hash" {
					lockAnotherHash(e)
				}
				e.Seed(string(e.root), e.files)
				e.SeedOutside("/names", content)
				p := e.Ports()
				p.Medium = countedMedium{p.Medium, &e.fetched}
				call := coreapi.FetchPlanAt
				if apply {
					call = coreapi.FetchAt
				}
				_, err := call(t.Context(), p, string(e.root), pinFile, coreapi.FetchAsk{NamesFile: "/names", State: state})
				broken := content == "re:(\n"
				// a plan reads no release, so it refuses neither of these
				due := apply || (where != "another hash" && where != "a tag naming another rulebook")
				switch {
				case err == nil && due:
					t.Errorf("%s, %s, apply %t: no refusal", where, list, apply)
				case broken && (!errors.Is(err, coreapi.ErrNotReady) || e.fetched != 0):
					t.Errorf("%s, %s, apply %t: %v after %d fetches, want not ready and none", where, list, apply, err, e.fetched)
				case err != nil && strings.Contains(err.Error(), madeUpName):
					t.Errorf("%s, %s, apply %t: %v", where, list, apply, err)
				}
				if _, written := e.File(e.root, state); written && broken {
					t.Errorf("%s, %s: the state file was written", where, list)
				}
			}
		}
	}
}

// TestExplainsFetchHidesAListedName: the fetch explain makes for a rule's id
// refuses in the same words. Risk: explain quotes the rulebook the pin names.
func TestExplainsFetchHidesAListedName(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, nil)
	e.files[".gragas/pin.json"] = fetchPins(t)["another hash"]
	lockAnotherHash(e)
	e.Seed(string(e.root), e.files)
	e.SeedOutside("/names", madeUpHash())
	e.ask.NamesFile = "/names"
	_, err := e.explain(t, "", untooled)
	if err == nil || strings.Contains(err.Error(), madeUpName) || !strings.Contains(err.Error(), "<name>") {
		t.Errorf("explain: %v", err)
	}
}
