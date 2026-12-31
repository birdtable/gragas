package coreapi_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestSinceWithAToolNotAskedListsWhatChangedByWhatThePinSays: a rule the
// pin left out at the ref is listed although a tool could not be asked,
// its state what the pin says of it, in the run and in the document. Risk: a
// state nobody judged said as held, or a change left out of the list.
func TestSinceWithAToolNotAskedListsWhatChangedByWhatThePinSays(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{
		atRef: func(files map[string]string) {
			files[".gragas/pin.json"] = strings.TrimSuffix(files[".gragas/pin.json"], "}\n") + `,"skip":[{"rule":"std.errors.1","reason":"r"}]}` + "\n"
		},
		wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
			history := p.History
			a.Since = "old"
			a.Readers.Refused = "a made-up refusal"
			a.OpenHistory = func() (port.History, error) { return history, nil }
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Listed) != 1 || got.Listed[0].Rule != "std.errors.1" || got.Listed[0].State != model.StateNotTaken || !got.ListedSince.Unasked {
		t.Fatalf("listed %+v, want std.errors.1 alone, not taken, the run one that could not ask", got.Listed)
	}
	doc, err := contract.EncodeRules(got.PinRulebook, got.PinVersion, got.ListedSince, got.Listed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `"state": "not_taken"`) {
		t.Errorf("the document does not say the state the pin knows:\n%s", doc)
	}
}

// TestARefThatIsAListedNameIsSaidByNoneOfTheRefusal: a ref that is not there
// and holds a listed name. Risk: the refusal masks the ref it names, and the
// history's own error beside it prints the ref as typed.
func TestARefThatIsAListedNameIsSaidByNoneOfTheRefusal(t *testing.T) {
	t.Parallel()
	_, _, err := placedProject{
		names: "quuxname\n",
		atRef: func(map[string]string) {},
		wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
			history := p.History
			a.Since = "quuxname"
			a.OpenHistory = func() (port.History, error) { return noSuchRef{history}, nil }
		},
	}.check(t)
	if err == nil || !strings.Contains(err.Error(), "no commit is found") {
		t.Fatalf("err = %v, want the ref not found", err)
	}
	if strings.Contains(err.Error(), "quuxname") {
		t.Errorf("the refusal prints the listed name: %s", err)
	}
}

// noSuchRef is a history that finds no commit, and names the ref as git does.
type noSuchRef struct{ port.History }

func (noSuchRef) Base(_ context.Context, _ model.Root, ref, _ string) (string, error) {
	return "", fmt.Errorf("%q names no commit", ref)
}
