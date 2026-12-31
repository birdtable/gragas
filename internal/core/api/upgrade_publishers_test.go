package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAnUpgradeAsksForThePublisherOfACheck: the plan names each check by a
// publisher the pin doesn't name, and each that went from one publisher to
// another, with the line that says yes; made to be applied without that yes it
// is refused, and nothing is written. Risk: a stranger's code arrives with a
// release and nobody was asked.
func TestAnUpgradeAsksForThePublisherOfACheck(t *testing.T) {
	t.Parallel()
	oak, birch := bookCheck{name: "no-loops", publisher: "@oak", text: "a"}, bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	elsewhere, given := birch, oak
	elsewhere.from, given.publisher = "globex", "birch"
	for name, c := range map[string]struct {
		m     codeMove
		lines []string // what the plan says of the open checks, each without its digest
		next  string   // the way on
		words bool     // the way on is words, not a line to type
	}{
		"a new publisher": {m: codeMove{was: []bookCheck{oak}, now: []bookCheck{oak, birch}, recorded: []string{"@oak"}},
			lines: []string{"no-dots by birch, "}, next: "gragas upgrade --apply --publisher birch"},
		"no publisher named so far": {m: codeMove{was: []bookCheck{oak}, now: []bookCheck{oak}},
			lines: []string{"no-loops by @oak, "}, next: "gragas upgrade --apply --publisher @oak"},
		"two publishers, one given": {m: codeMove{now: []bookCheck{oak, birch}, given: []string{"@oak"}},
			lines: []string{"no-dots by birch, "}, next: "gragas upgrade --apply --publisher birch"},
		"two publishers, none given": {m: codeMove{now: []bookCheck{oak, birch}},
			lines: []string{"no-loops by @oak, ", "no-dots by birch, "}, next: "gragas upgrade --apply --publisher @oak --publisher birch"},
		"from one named publisher to another": {m: codeMove{was: []bookCheck{oak}, now: []bookCheck{given}, recorded: []string{"@oak", "birch"}},
			lines: []string{"no-loops by birch, which was by @oak, "}, next: "gragas upgrade --apply --publisher birch"},
		"a check of another rulebook": {m: codeMove{now: []bookCheck{elsewhere}},
			lines: []string{"no-dots by birch, as globex's release says, "}, next: "gragas upgrade --apply --publisher birch"},
		"a pin moved by hand": {m: codeMove{now: []bookCheck{birch}, moved: true},
			lines: []string{"no-dots by birch, "}, next: "gragas upgrade --apply --publisher birch"},
		"a publisher the names list holds": {m: codeMove{now: []bookCheck{{name: "no-dots", publisher: madeUpName, text: "b"}}, names: madeUpHash()},
			lines: []string{"no-dots by <name>, "}, next: "say yes with --publisher and each name; the names list hides one", words: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ch, r, err := c.m.upgrade(t)
			if r != nil || err != nil {
				t.Fatalf("got %s, %v; want a plan", said(r), err)
			}
			shown, ok := ch.Preview(t.Context())
			if !ok {
				t.Fatalf("the plan was not made: %+v", shown)
			}
			got := strings.Split(sectionOf(shown.Plan, openTitle), "\n")
			if len(got) != len(c.lines) {
				t.Fatalf("the plan says of open checks\n%s\nwant %d", strings.Join(got, "\n"), len(c.lines))
			}
			for i, want := range c.lines {
				if !strings.HasPrefix(got[i], want+"sha256:") {
					t.Errorf("line %d is %q, want %q and a digest", i+1, got[i], want)
				}
			}
			why, next, words := ch.Unanswered()
			if why == "" || words != c.words || !strings.HasPrefix(next, c.next) || !words && next != c.next {
				t.Errorf("the way on is %q (words: %v) for %q, want %q", next, words, why, c.next)
			}
			before := upFiles(w)
			out := ch.Apply(t.Context(), "")
			if out.Word != model.Refused || len(out.Changes) > 0 {
				t.Fatalf("applied without the yes it ended %+v, want refused with nothing written", out)
			}
			if s := said(out.Refusal); !strings.Contains(s, "by publishers this project has not said yes to") || !strings.Contains(s, c.next) || c.m.names != "" && strings.Contains(s, madeUpName) {
				t.Errorf("the refusal says\n%s\nwant the way on %q and no listed name", s, c.next)
			}
			for p, text := range upFiles(w) {
				if text != before[p] {
					t.Errorf("a refused upgrade changed %s to\n%s", p, text)
				}
			}
		})
	}
}

// TestAnUpgradeTakesThePublishersItWasGiven: with the yes the upgrade writes
// the publishers to the pin beside those it named, and one line of the history
// for each check taken, with the release and the check's digest; a release
// whose publishers the pin names asks nothing. Risk: a yes nobody can look up,
// or one that is lost at the next move.
func TestAnUpgradeTakesThePublishersItWasGiven(t *testing.T) {
	t.Parallel()
	oak, birch := bookCheck{name: "no-loops", publisher: "@oak", text: "a"}, bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	other := bookCheck{name: "no-tabs", publisher: "birch", text: "c"}
	for name, c := range map[string]struct {
		m     codeMove
		pin   string
		taken []bookCheck
	}{
		"a new publisher":        {codeMove{was: []bookCheck{oak}, now: []bookCheck{oak, birch}, recorded: []string{"@oak"}, given: []string{"birch"}}, "@oak birch", []bookCheck{birch}},
		"two publishers":         {codeMove{now: []bookCheck{oak, birch}, given: []string{"birch", "@oak"}}, "@oak birch", []bookCheck{oak, birch}},
		"two checks of one":      {codeMove{now: []bookCheck{birch, other}, given: []string{"birch"}}, "birch", []bookCheck{birch, other}},
		"one the pin names":      {codeMove{was: []bookCheck{oak}, now: []bookCheck{oak}, recorded: []string{"@oak"}}, "@oak", nil},
		"one named and given":    {codeMove{was: []bookCheck{oak}, now: []bookCheck{oak}, recorded: []string{"@oak"}, given: []string{"@oak"}}, "@oak", nil},
		"a named one with none":  {codeMove{was: []bookCheck{oak}, now: []bookCheck{birch}, recorded: []string{"@oak"}, given: []string{"birch"}}, "@oak birch", []bookCheck{birch}},
		"no check in either one": {codeMove{}, "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ch, r, err := c.m.upgrade(t)
			if r != nil || err != nil {
				t.Fatalf("got %s, %v; want a plan", said(r), err)
			}
			if out := ch.Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
				t.Fatalf("the upgrade ended %+v, want done", out)
			}
			if got := publishersIn(t, w, upRepo); got != c.pin {
				t.Errorf("the pin names the publishers %q, want %q", got, c.pin)
			}
			h := historyOf(w, upRepo)
			if got := strings.Count(h, `"kind":"publisher"`); got != len(c.taken) {
				t.Errorf("the history has %d yes to a publisher, want %d:\n%s", got, len(c.taken), h)
			}
			for _, k := range c.taken {
				if want := `"entity":"release:fixture-parent@1.2.0 publisher:` + k.publisher + ` check:` + k.name + `"`; !strings.Contains(h, want) || !strings.Contains(h, k.digest(t)) {
					t.Errorf("the history does not hold %s with %s:\n%s", want, k.digest(t), h)
				}
			}
		})
	}
}

// TestAnUpgradeRefusesAYesToNothing: a publisher no check of the release is by,
// a name that is no publisher's, and a yes where the lock is at the release
// already are each refused, the malformed name not repeated. Risk: a yes that
// waits in the pin for a check nobody has seen.
func TestAnUpgradeRefusesAYesToNothing(t *testing.T) {
	t.Parallel()
	birch := bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	for name, c := range map[string]struct {
		m         codeMove
		says, not string
	}{
		"a publisher with no check":        {codeMove{now: []bookCheck{birch}, given: []string{"birch", "rowan"}}, "no check of release 1.2.0 of fixture-parent is by rowan, so there is nothing to say yes to", "by birch"},
		"one the release before had":       {codeMove{was: []bookCheck{birch}, given: []string{"birch"}}, "no check of release 1.2.0 of fixture-parent is by birch", ""},
		"a listed one with no check":       {codeMove{now: []bookCheck{birch}, given: []string{madeUpName}, names: madeUpHash()}, "is by <name>, so there is nothing", madeUpName},
		"a name that is no publisher's":    {codeMove{now: []bookCheck{birch}, given: []string{"Birch Ltd"}}, "a name given with --publisher is not a publisher's", "Birch Ltd"},
		"no name":                          {codeMove{now: []bookCheck{birch}, given: []string{""}}, "a name given with --publisher is not a publisher's", ""},
		"the lock is at the release":       {codeMove{was: []bookCheck{birch}, given: []string{"birch"}, version: "1.0.0"}, "gragas init --publisher birch --apply", ""},
		"at the release, a malformed name": {codeMove{was: []bookCheck{birch}, given: []string{"Birch Ltd"}, version: "1.0.0"}, "a name given with --publisher is not a publisher's", "Birch Ltd"},
		"at the release, a publisher is listed": {codeMove{was: []bookCheck{{name: "no-dots", publisher: madeUpName, text: "b"}}, given: []string{madeUpName}, version: "1.0.0", names: madeUpHash()},
			"say yes with gragas init and the same --publisher", madeUpName},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ch, r, err := c.m.upgrade(t)
			if ch != nil || err != nil || r == nil || r.Word() != model.Refused {
				t.Fatalf("got a change: %v, %s, %v; want refused", ch != nil, said(r), err)
			}
			if s := said(r); !strings.Contains(s, c.says) || c.not != "" && strings.Contains(s, c.not) {
				t.Errorf("the refusal says\n%s\nwant %q and never %q", s, c.says, c.not)
			}
			if h := historyOf(w, upRepo); h != "" {
				t.Errorf("a refused upgrade wrote the history\n%s", h)
			}
		})
	}
}

// TestAnUpgradeTakesNoReleaseWhoseChecksDisagreeWithItsTable: a check whose
// files have another digest than its row, a folder with no row and a row with
// no folder each stop the upgrade before a yes is asked for. Risk: a yes to a
// publisher covers files its row does not speak for.
func TestAnUpgradeTakesNoReleaseWhoseChecksDisagreeWithItsTable(t *testing.T) {
	t.Parallel()
	birch := bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	for name, spoil := range disagreements() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, ch, r, err := codeMove{now: []bookCheck{birch}, given: []string{"birch"}, spoil: spoil}.upgrade(t)
			if ch != nil || r == nil && err == nil {
				t.Fatalf("got a change: %v, %s, %v; want no plan", ch != nil, said(r), err)
			}
			if err != nil && !strings.Contains(err.Error(), "no-") || err == nil && !strings.Contains(said(r), "no-") {
				t.Errorf("got %s, %v; want the check named", said(r), err)
			}
			if got := publishersIn(t, w, upRepo); got != "" {
				t.Errorf("the pin names %q after an upgrade that was refused", got)
			}
		})
	}
}
