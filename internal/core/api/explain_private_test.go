package coreapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: a private rule's example pair read from the release's files,
// which no shown book covers.
func TestExplainShowsNoExampleOfAPrivateRulebookWhereThePinDoesNotSayPrivate(t *testing.T) {
	t.Parallel()
	pin, err := project.RenderPin(model.Pin{Rulebook: "example", Source: explainSource, Version: "0.9.0", Tags: model.DeclaredTags([]string{"go"}, []string{"service"}), Format: 1, Private: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, marked := range []bool{false, true} {
		extra := map[string]string{}
		if marked {
			extra[".gragas/pin.json"] = string(pin)
		}
		e := explainWorldOfBook(t, func(b *model.Book) { b.Identity.Private = true }, func(r map[string]string) {
			r[goodFile] = "// MARKERWORD\n"
		}, extra)
		got, err := e.explain(t, "", untooled)
		if err != nil {
			t.Fatal(err)
		}
		said, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(said), "MARKERWORD") != marked {
			t.Errorf("marked %v: explain says %s", marked, said)
		}
	}
}
