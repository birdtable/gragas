package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// unlistedVersions is a medium whose versions cannot be listed.
type unlistedVersions struct {
	port.Medium
	err error
}

func (m unlistedVersions) Versions(context.Context, string) ([]string, []string, error) {
	return nil, nil, m.err
}

// unreadListMedium is a medium whose withdrawn list cannot be read.
type unreadListMedium struct {
	port.Medium
	err error
}

func (m unreadListMedium) Withdrawn(context.Context, string) (model.TipFile, error) {
	return model.TipFile{}, m.err
}

// upgradeNamed is an upgrade of u's project with the names list names, through
// ports that medium changes: what it says of its refusal, and the word.
func upgradeNamed(t *testing.T, u upProject, names string, medium func(port.Medium) port.Medium) (model.Word, string) {
	t.Helper()
	if names != "" {
		u.ask = func(a *coreapi.ProjectAsk) { a.NamesFile = "/names" }
	}
	w := upWorld(t, u)
	w.SeedOutside("/names", names+"\n")
	p := w.Ports()
	if medium != nil {
		p.Medium = medium(p.Medium)
	}
	_, r, err := upgradeWith(t, p, w, u)
	if r != nil {
		return r.Word(), r.Observed() + "\n" + strings.Join(r.Steps(), "\n")
	}
	if errors.Is(err, coreapi.ErrNotReady) {
		return model.NotReady, allSaid(err)
	}
	return model.Failed, allSaid(err)
}

// TestAnUpgradeRefusedSaysNoListedName: what an upgrade refuses, and the line
// it offers, are said with <name> where a listed name stood, on the word it
// ends on; with no list the words stand, and with one that cannot be read
// nothing of the project or the source is said. Risk: a rulebook's, a source's
// or a list's word reaches the screen.
func TestAnUpgradeRefusedSaysNoListedName(t *testing.T) {
	t.Parallel()
	all := []string{"1.0.0", "1.2.0"}
	at := upProject{lists: all, pin: "1.0.0", lock: "1.0.0"}
	listed := func(list string) upProject {
		u := at
		u.withdrawn = list
		return u
	}
	// the tag of the pin's release states another fingerprint than its files have
	held := upProject{lists: all, pin: "1.2.0", lock: "1.0.0", git: true,
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedTag(upFrom, "v1.2.0", strings.Repeat("ab", 20), porttest.TagMessage("fixture-parent", "1.2.0", "t2:"+strings.Repeat("0", 64)))
		}}
	given := listed("format: 1\nwithdrawn:\n  - {release: 1.2.0, reason: a rule that refuses good code, date: 2026-11-20}\n")
	given.given = "1.2.0"
	newerState := at
	newerState.files = map[string]string{upState: jsonLine("format: 9\n")}
	unlisted := func(m port.Medium) port.Medium {
		return unlistedVersions{m, errors.New("the host " + madeUpName + " did not answer")}
	}
	unread := func(m port.Medium) port.Medium {
		return unreadListMedium{m, errors.New("the host " + madeUpName + " did not answer")}
	}
	for where, c := range map[string]struct {
		u      upProject
		name   string
		medium func(port.Medium) port.Medium
		word   model.Word
	}{
		"a pin's release refused": {u: held, name: "fixture-parent", word: model.Refused},
		"versions not listed":     {u: at, name: madeUpName, medium: unlisted, word: model.NotReady},
		"a hint":                  {u: at, name: "versions", medium: unlisted, word: model.NotReady},
		"a list refused":          {u: listed("format: 1\nwithdrawn: 3\n"), name: "fixture-parent", word: model.Refused},
		"a newer list":            {u: listed("format: 2\nwithdrawn: []\n"), name: "fixture-parent", word: model.NotReady},
		"a list not read":         {u: at, name: madeUpName, medium: unread, word: model.NotReady},
		"a withdrawn target":      {u: given, name: "refuses", word: model.Refused},
		"a newer state file":      {u: newerState, name: "state", word: model.NotReady},
	} {
		word, said := upgradeNamed(t, c.u, c.name, c.medium)
		if word != c.word || strings.Contains(said, c.name) || !strings.Contains(said, "<name>") {
			t.Errorf("%s: %s says %q", where, word, said)
		}
		if _, plain := upgradeNamed(t, c.u, "", c.medium); !strings.Contains(plain, c.name) || strings.Contains(plain, "<name>") {
			t.Errorf("%s, no list: %q", where, plain)
		}
	}
	word, said := upgradeNamed(t, held, "re:(", nil)
	if word != model.NotReady || strings.Contains(said, "fixture-parent") || strings.Contains(said, "1.2.0") {
		t.Errorf("a list not read: %s says %q", word, said)
	}
}

// TestNothingToUpgradeSaysNoWithdrawnWordRaw: the withdrawn list's reason, said
// where there is nothing newer, holds neither a listed name nor a login, behind
// an escape too. Risk: the source's own word is printed as the upgrade ends.
func TestNothingToUpgradeSaysNoWithdrawnWordRaw(t *testing.T) {
	t.Parallel()
	for secret, mark := range saidNot() {
		u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.2.0", lock: "1.2.0",
			withdrawn: "format: 1\nwithdrawn:\n  - {release: 1.2.0, reason: \"x\\t" + secret + "\", date: 2026-11-20}\n"}
		_, said := upgradeNamed(t, u, madeUpName, nil)
		if !strings.Contains(said, "1.2.0 is withdrawn") || strings.Contains(said, mark) {
			t.Errorf("says %q", said)
		}
	}
}

// TestARefusedWithdrawnListSaysNoPartOfAListedName: a key the withdrawn list
// does not take is said before it is cut. Risk: a listed name is shown in part.
func TestARefusedWithdrawnListSaysNoPartOfAListedName(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: "1.0.0", lock: "1.0.0",
		withdrawn: "format: 1\nwithdrawn: []\n\"" + strings.Repeat("x", 72) + " zorb quux\": 1\n"}
	if _, said := upgradeNamed(t, u, "", nil); !strings.Contains(said, "zorb") {
		t.Fatalf("the cut does not fall inside the words: %q", said)
	}
	var p port.Ports
	u.ask = func(a *coreapi.ProjectAsk) {
		a.NamesFile, a.Releases.Say = "/names", coreapi.SayBeforeCut(p.Owned, "/names")
	}
	w := upWorld(t, u)
	w.SeedOutside("/names", "zorb quux\n")
	p = w.Ports()
	_, r, err := upgradeWith(t, p, w, u)
	if r == nil {
		t.Fatalf("no refusal: %v", err)
	}
	if said := r.Observed(); r.Word() != model.Refused || !strings.Contains(said, "<name>") || strings.Contains(said, "zorb") {
		t.Errorf("%s says %q", r.Word(), said)
	}
}
