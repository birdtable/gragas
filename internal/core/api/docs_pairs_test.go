package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// Risk: one example that cannot be shown leaves a rulebook without its pages.
func TestAnExampleThatCannotBeShownIsSaidAndTheOtherPairsStand(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("held", map[string]string{
		"pairs/go.a.1/1/good.go": "good()\n", "pairs/go.a.1/1/bad.go": "caf\xe9\n",
		"pairs/go.a.2/1/good.go": "good()\n", "pairs/go.a.2/1/bad.go": "bad()\n",
		"pairs/go.a.3/1/good.go": "good()\n",
		"pairs/go.a.4/1/good.go": "good()\n", "pairs/go.a.4/1/bad.go": strings.Repeat("x", proof.MostExample+1),
	})
	pairs, err := docsPairs(w.Ports(), project.Loaded{Rulebook: root}, "", []model.Rule{{ID: "go.a.1"}, {ID: "go.a.2"}, {ID: "go.a.3"}, {ID: "go.a.4"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for rule, why := range map[string]string{"go.a.1": "bad.go is not UTF-8 text", "go.a.3": "0 files of its bad side", "go.a.4": "bad.go is over the "} {
		if got := pairs[rule]; len(got) != 1 || got[0].Good.File != "" || got[0].Bad.Text != "" ||
			!strings.HasPrefix(got[0].Good.Text, "pair 1 is not shown: ") || !strings.Contains(got[0].Good.Text, why) {
			t.Errorf("%s: %+v, want no files and a sentence with %q", rule, got, why)
		}
	}
	if got := pairs["go.a.2"]; len(got) != 1 || got[0].Good.Text != "good()\n" || got[0].Bad.Text != "bad()\n" {
		t.Errorf("the whole pair: %+v", got)
	}
}

// TestAnExampleAndACellReadAListedNameAsItShows: an example of a pair and a
// cell of a query's row hide a listed name as a reader sees it.
//
// Risk: a listed name that leaves in a page or in a query's answer.
func TestAnExampleAndACellReadAListedNameAsItShows(t *testing.T) {
	t.Parallel()
	listed, err := format.ParseNames([]byte("acme/widget\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, form := range []string{`\/`, "%252F", "&#x2F;"} {
		written, other := `{"repo":"acme`+form+`widget"}`, `{"path":"a`+form+`b"}`
		w := porttest.NewWorld(t)
		root := w.Seed("held", map[string]string{"pairs/go.a.1/1/good.json": written, "pairs/go.a.1/1/bad.json": other})
		pairs, err := docsPairs(w.Ports(), project.Loaded{Rulebook: root}, "", []model.Rule{{ID: "go.a.1"}}, listed)
		if err != nil || len(pairs["go.a.1"]) != 1 {
			t.Fatalf("%+v, %v", pairs, err)
		}
		if got := pairs["go.a.1"][0]; got.Good.Text != format.MaskedName || got.Bad.Text != other {
			t.Errorf("the page shows %q and %q", got.Good.Text, got.Bad.Text)
		}
		answer := maskAnswer(listed, model.QueryAnswer{Rows: model.StoreRows{Rows: [][]any{{written, other}}}})
		if got := answer.Rows.Rows[0]; got[0] != format.MaskedName || got[1] != other {
			t.Errorf("the row says %q", got)
		}
	}
}

// TestAPagesPairsSayNoLoginAsItsFilesDo: an example of JSON is said string by
// string, another one word by word, and one with no login keeps its bytes.
//
// Risk: a password in an example is published, or an example is shown changed.
func TestAPagesPairsSayNoLoginAsItsFilesDo(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	const registry = "{\"registry\":\"https://h.test\",\"scope\":\"@acme\"}\n"
	root := w.Seed("held", map[string]string{
		"pairs/go.a.1/1/good.json": registry,
		"pairs/go.a.1/1/bad.json":  "{\"b\": \"" + fileLogin + "\",\n \"a\": \"https:\\/\\/someone:kumquat\\u0040host.example\\/r\"}\n",
		"pairs/go.a.1/2/good.md":   "see ssh://git@host.example/r  now\n",
		"pairs/go.a.1/2/bad.md":    "see " + fileLogin + "  now\n",
	})
	pairs, err := docsPairs(w.Ports(), project.Loaded{Rulebook: root}, "", []model.Rule{{ID: "go.a.1"}}, nil)
	if err != nil || len(pairs["go.a.1"]) != 2 {
		t.Fatalf("%+v, %v", pairs, err)
	}
	first, second := pairs["go.a.1"][0], pairs["go.a.1"][1]
	for _, c := range []struct{ got, want string }{
		{first.Good.Text, registry},
		{first.Bad.Text, `{"a":"` + loginNotShown + `","b":"` + loginNotShown + `"}` + "\n"},
		{second.Good.Text, "see ssh://git@host.example/r  now\n"},
		{second.Bad.Text, "see " + loginNotShown + "  now\n"},
	} {
		if c.got != c.want {
			t.Errorf("the page shows %q, want %q", c.got, c.want)
		}
	}
}

// busyDisk fails every bounded read with the system's words and a full path.
type busyDisk struct{ port.Tree }

func (busyDisk) ReadWithin(model.Root, string, int64, port.Names) ([]byte, error) {
	return nil, errors.New("read /whole/path/held/bad.go: input/output error")
}

// Risk: a disk that was busy once is told on a published page, with a path of
// the machine that ran the export.
func TestAReadThatFailsHereEndsTheExportWithoutTheSystemsWords(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("held", map[string]string{"pairs/go.a.1/1/good.go": "good()\n", "pairs/go.a.1/1/bad.go": "bad()\n"})
	p := w.Ports()
	p.Tree = busyDisk{p.Tree}
	pairs, err := docsPairs(p, project.Loaded{Rulebook: root}, "", []model.Rule{{ID: "go.a.1"}}, nil)
	const want = "go.a.1: pair 1: pairs/go.a.1/1/good.go could not be read"
	if pairs != nil || !errors.Is(err, ErrNotReady) || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "/whole/") {
		t.Errorf("%v %v, want no pairs and %q alone", pairs, err, want)
	}
}
