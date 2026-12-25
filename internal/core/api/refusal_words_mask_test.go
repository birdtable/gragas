package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALedgersRefusalHidesAListedName: waive and baseline refuse a request with
// each word they quote masked before it is escaped, a path part by part, in
// what they say and in the way on, and the sentence around them stands. The same
// holds for a refusal the plan first meets under the lock.
//
// Risk: a refusal says the name a plan would hide, or a whole sentence goes for
// one word. Planted: the refusals not masked, a path masked whole, the word
// escaped first, and an old record's file said as it is.
func TestALedgersRefusalHidesAListedName(t *testing.T) {
	t.Parallel()
	waive := func(edit func(*model.WaiveRule)) func(*testing.T, port.Ports, coreapi.LedgerAsk) (*coreapi.Change, *model.Refusal, error) {
		req := model.WaiveRule{Rule: "std.errors.2", Path: "internal/a.go", Reason: "Old code.", Kind: model.WaiverKinds()[0], Owner: "team-a", Expiry: "2027-01-01"}
		edit(&req)
		return func(t *testing.T, p port.Ports, la coreapi.LedgerAsk) (*coreapi.Change, *model.Refusal, error) {
			t.Helper()
			return coreapi.Waive(t.Context(), p, model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-2"}, la, req)
		}
	}
	count := func(edit func(*model.CountBaseline)) func(*testing.T, port.Ports, coreapi.LedgerAsk) (*coreapi.Change, *model.Refusal, error) {
		req := firstCount()
		edit(&req)
		return func(t *testing.T, p port.Ports, la coreapi.LedgerAsk) (*coreapi.Change, *model.Refusal, error) {
			t.Helper()
			return coreapi.Baseline(t.Context(), p, model.ChangeAsk{Command: "gragas baseline", Applies: "gragas baseline --apply", Who: testWho, Run: "run-2"}, la, req)
		}
	}
	for name, c := range map[string]struct {
		of         func(*testing.T, port.Ports, coreapi.LedgerAsk) (*coreapi.Change, *model.Refusal, error)
		word       string
		files      map[string]string
		says, hint string
	}{
		"a waiver's rule": {waive(func(r *model.WaiveRule) { r.Rule = madeUpName }), madeUpName, nil,
			"no rule of the release the lock names has the id or alias <name>", "gragas waive --help"},
		"a waiver's path": {waive(func(r *model.WaiveRule) { r.Path = "/work/" + madeUpName + "/a.go" }), madeUpName, nil,
			`--path "/work/<name>/a.go" is not`, project.WaiveLine},
		"a waiver's kind, behind an escape": {waive(func(r *model.WaiveRule) { r.Kind = model.WaiverKind("x\u202e" + madeUpName) }), madeUpName, nil,
			`<name>" is not one of `, project.WaiveLine},
		"a baseline's rule": {count(func(r *model.CountBaseline) { r.Rule = madeUpName }), madeUpName, nil,
			"no rule of the release the lock names has the id or alias <name>", "gragas baseline --help"},
		"a baseline that is not there": {count(func(r *model.CountBaseline) { *r = model.CountBaseline{ID: madeUpName, Count: 1, Counted: true} }), madeUpName, nil,
			"the baselines file holds no baseline <name>, and a new one gives --rule", project.BaselineLine},
		"an old record's folder": {waive(func(*model.WaiveRule) {}), madeUpName, map[string]string{".gragas/" + madeUpName + "/w.yaml": "a\n"},
			".gragas/<name>/w.yaml is not read any more", "save it as .gragas/<name>/w.json"},
	} {
		for list, hidden := range map[string]bool{hashOf(c.word): true, "^" + c.word + "$\n": true, otherHash(): false} {
			p, la := ledgerIn(t, list, ledgerFiles(madeUpName))
			for at, text := range c.files {
				if err := p.Writer.Replace(ledgerRoot(t, p), at, []byte(text)); err != nil {
					t.Fatal(err)
				}
			}
			ch, r, err := c.of(t, p, la)
			if ch != nil || r == nil || err != nil {
				t.Errorf("%s: change %v, refusal %v, err %v; want it refused", name, ch != nil, r, err)
				continue
			}
			all := r.Observed() + " " + r.Hint()
			if strings.Contains(all, c.word) == hidden {
				t.Errorf("%s, under %q: %s", name, list, all)
			}
			if hidden && (!strings.Contains(r.Observed(), c.says) || !strings.Contains(r.Hint(), c.hint)) {
				t.Errorf("%s, under %q: %q, hint %q; want %q and %q", name, list, r.Observed(), r.Hint(), c.says, c.hint)
			}
		}
	}
}

// ledgerRoot is the root of the project of ledgerIn.
func ledgerRoot(t *testing.T, p port.Ports) model.Root {
	t.Helper()
	root, err := p.Tree.Open(upRepo)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// TestAWithdrawalsRefusalHidesAListedName: withdraw refuses a release it has no
// tag for, a reason that is none and a list that does not parse with the release
// and each of their words masked. A line of the list that is a version and no
// more finds it. Risk and planted failure: as for a ledger's, and a member's name
// asked for once it is cut and quoted.
func TestAWithdrawalsRefusalHidesAListedName(t *testing.T) {
	t.Parallel()
	const byHand = "fix withdrawn.yaml by hand, then withdraw again"
	const escaped = "format: 1\n\"a\\n" + madeUpName + "\": 1\nwithdrawn: []\n"
	long := "format: 1\n\"" + strings.Repeat("a", 73) + " " + madeUpName + "\": 1\nwithdrawn: []\n"
	for name, c := range map[string]struct {
		held, list string
		req        model.WithdrawRelease
		says, hint string
	}{
		"no tag": {"", "^2\\.0\\.0$\n", withdrawReq("2.0.0"),
			"<name> is not a release of this rulebook: it has no tag v<name>, and", "git tag --list 'v*'"},
		"no reason": {"", "^1\\.0\\.0$\n", model.WithdrawRelease{Release: "1.0.0", Reason: " "}, "", "gragas withdraw --help"},
		"a list with an unknown member": {"format: 1\n" + madeUpName + ": 1\nwithdrawn: []\n", "^" + madeUpName + "$\n", withdrawReq("1.0.0"),
			"<name>", byHand},
		"a member behind an escape, a hash": {escaped, hashOf(madeUpName), withdrawReq("1.0.0"), `"a\n<name>" is no key`, byHand},
		"a member behind an escape":         {escaped, "^" + madeUpName + "$\n", withdrawReq("1.0.0"), `"a\n<name>" is no key`, byHand},
		"a member over the cut, a hash":     {long, hashOf(madeUpName), withdrawReq("1.0.0"), `a <name>" is no key`, byHand},
		"a member over the cut":             {long, "^" + madeUpName + "$\n", withdrawReq("1.0.0"), `a <name>" is no key`, byHand},
		"a list that is no YAML":            {"format: 1\n" + madeUpName + ": 1\n" + madeUpName + ": 2\n", "^" + madeUpName + "$\n", withdrawReq("1.0.0"), "withdrawn.yaml: ", byHand},
	} {
		w, root := withdrawWorld(t, c.held)
		w.SeedOutside("/names", c.list)
		a := changeAsk(root, "gragas withdraw")
		a.NamesFile = "/names"
		_, r := withdraw(t, w, a, c.req)
		if r == nil || !strings.Contains(r.Observed(), c.says) || r.Hint() != c.hint || strings.Contains(r.Observed(), madeUpName[:4]) || strings.Contains(r.Observed(), "2.0.0") {
			t.Errorf("%s: refused %+v; want %q and the hint %q", name, r, c.says, c.hint)
		}
	}
}

// TestAFileInTheWayIsSaidUnderTheNamesList: a refusal over a file someone
// changed says its path part by part and each line that would go word by word,
// before the line is cut and quoted, in preset and in upgrade. A line with a
// login is not said, with a list or with none.
//
// Risk: a line of a person's file printed with the name in it, or with half a
// name after the cut. Planted: the line cut first, asked for whole or not at
// all, and the path said as it is.
func TestAFileInTheWayIsSaidUnderTheNamesList(t *testing.T) {
	t.Parallel()
	const would = " was changed after it was placed, and what it holds that would go is "
	const hidden = ".gragas/presets/<name>/<name>" + would
	for name, c := range map[string]struct{ list, have, says, hint string }{
		"over the cut":        {hashOf(madeUpName), overTheCut, placedAt + would + cutSaid(), placedAt},
		"at a line's end":     {"^" + madeUpName + "$\n", "a " + madeUpName + "\n", placedAt + would + `"a <name>\n"`, placedAt},
		"in quote marks":      {"^" + madeUpName + "$\n", "owner: '" + madeUpName + "'\n", placedAt + would + `"owner: '<name>'\n"`, placedAt},
		"a login":             {otherHash(), loginOverTheCut, placedAt + would + loginSaid, placedAt},
		"a login, no list":    {"", loginOverTheCut, placedAt + would + loginSaid, placedAt},
		"the file's own path": {hashOf("standin"), "mine\n", hidden + `"mine`, "move .gragas/presets/<name>/<name> away"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", places: map[string]string{"1.0.0": placedText}}
			u.files = map[string]string{upLock: presetHolds(t, u, placedText), placedAt: c.have}
			_, _, _, change := presetIn(t, underList(u, c.list))
			ch, err := change()
			if err != nil {
				t.Fatal(err)
			}
			out := ch.Apply(t.Context(), "")
			if out.Word != model.Refused || out.Refusal == nil {
				t.Fatalf("outcome = %+v, want it refused", out)
			}
			up := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", places: map[string]string{"1.0.0": placedText, "1.1.0": "new\n"}}
			up.spoil = mergesOwn()
			r := up.release(t, "1.0.0")
			up.files = map[string]string{placedAt: c.have, upLock: holding(upLockOf("1.0.0", porttest.TreeSum(r), r), placedText)}
			up.plant = func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				joins(w, rootOf(t, w))
				approvesShipped(w, up.release(t, "1.1.0"))
			}
			_, _, ref, err := upgraded(t, underList(up, c.list))
			if err != nil || ref == nil || !strings.Contains(ref.Observed(), strings.TrimSuffix(c.says, `\n"`)) || !strings.Contains(ref.Hint(), c.hint) {
				t.Errorf("an upgrade is refused as %+v, %v; want %s and %s", ref, err, c.says, c.hint)
			}
			if got := out.Refusal.Observed(); !strings.HasPrefix(got, strings.TrimSuffix(c.says, `\n"`)) || !strings.Contains(out.Refusal.Hint(), c.hint) {
				t.Errorf("refused as %s, hint %s; want %s and %s", got, out.Refusal.Hint(), c.says, c.hint)
			}
		})
	}
}

// TestACommentThatCannotBeFilledInHidesAListedName: the refusal of a plugin's
// suppression comment names its tool and quotes the comment only where no name
// of the list is in it. Risk: a plugin's own words said past the list. Planted:
// the error as it was made.
func TestACommentThatCannotBeFilledInHidesAListedName(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	p := wiringPlugin("lint-a", nil)
	p.Facts.Waive = &plugin.Waive{Comment: "// \u202e" + madeUpName + " {"}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "lint-a", Version: "1.0.0"}, p)
	g := project.Waived{Waiver: model.Waiver{ID: "w-3", Rule: "go.errors.1"}, Bindings: []model.Binding{{Tool: "lint-a", Key: "plain"}}}
	for list, want := range map[string]string{
		madeUpHash():              "the suppression comment of lint-a: it cannot be filled in, and it holds a name on the names list and is not given",
		hashOf("lint a"):          "the suppression comment of <name>: ",
		otherHash():               "the suppression comment of lint-a: // \\u202e" + madeUpName + " {: the { at byte ",
		"^" + madeUpName + "x$\n": "the suppression comment of lint-a: // ",
	} {
		w.SeedOutside("/names", list)
		say, err := coreapi.MaskWords(w.Ports().Owned, "/names")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := coreapi.SuppressionSaid(t.Context(), w.Ports().Plugins, root, g, say); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("under %q: %v, want %q", list, err, want)
		}
	}
}
