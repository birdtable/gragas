package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPlanKeepsTheLockRowOfAFileItCannotShow: an upgrade that can't show a
// placed file, since the plugin that builds it is not approved, leaves the
// file's row in the lock it plans as the lock has it, and neither writes the file
// nor says that it goes. Once the plugins are approved the file and its row are
// those of the new release.
//
// Risk: a lock that forgets a file the release placed, so nothing holds the file
// any more. Planted: the file left out of the rows handed to the plan.
func TestAPlanKeepsTheLockRowOfAFileItCannotShow(t *testing.T) {
	t.Parallel()
	const before, after = "the older lines\n", "the newer lines\n"
	u := movedPlaces(t, map[string]string{"1.3.0": before, "1.4.0": after}, before+ownText, before+ownText, ownText)
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		joins(w, rootOf(t, w)) // and none of them is approved yet
	}
	w := upWorld(t, u)
	ch := planned(t, w, u)
	out, _ := ch.Preview(t.Context())
	if why, _, _ := ch.Unanswered(); !strings.Contains(why, placedAt) {
		t.Fatalf("the plan is unanswered for %q, want the file %s it can't build", why, placedAt)
	}
	kept, found := plannedRows(t, out.Plan)[placedAt]
	if want := digest.Prefixed([]byte(before + ownText)); !found || kept != want {
		t.Errorf("the lock planned holds %s as %q (there: %v), want the row it had, %s", placedAt, kept, found, want)
	}
	for _, f := range out.Plan.Files {
		if f.Path == placedAt {
			t.Errorf("the plan writes the file it can't show: %+v", f)
		}
	}
	if says := allLines(out.Plan); strings.Contains(says, placedAt+": ") {
		t.Errorf("the plan says what becomes of the file it can't show:\n%s", says)
	}

	approvesShipped(w, u.release(t, "1.4.0"))
	if done := planned(t, w, u).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the apply ends %q, %+v, %v; want done", done.Word, done.Refusal, done.Cause)
	}
	if text, _ := w.File(upRepo, placedAt); text != after+ownText {
		t.Errorf("%s is %q, want %q", placedAt, text, after+ownText)
	}
	if got, want := lockTools(t, w, upRepo)[placedAt], digest.Prefixed([]byte(after+ownText)); got != want {
		t.Errorf("the lock holds %s as %q, want %s", placedAt, got, want)
	}
}

// plannedRows are the tool files of the lock a plan writes, digest by path.
func plannedRows(t *testing.T, p model.Plan) map[string]string {
	t.Helper()
	for _, f := range p.Files {
		if f.Path != upLock {
			continue
		}
		lock, err := project.ReadLockRecord(upLock, f.Data)
		if err != nil {
			t.Fatalf("the lock planned does not read: %v", err)
		}
		out := map[string]string{}
		for _, row := range lock.Tools {
			out[row.Path] = row.Digest
		}
		return out
	}
	t.Fatalf("the plan writes no %s: %+v", upLock, p.Files)
	return nil
}

// checkedBringers are init and upgrade to a release that ships a check by birch
// beside the plugin that merges the project's settings, given the publishers
// given.
func checkedBringers(given []string) map[string]func(t *testing.T) bringing {
	birch := bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	return map[string]func(*testing.T) bringing{
		"init": func(t *testing.T) bringing {
			t.Helper()
			tree := placingRelease(t)
			shipsPlugin(t, tree, "standin", places, mergesOwn()...)
			tree = withChecks(t, tree, birch)
			w, _, f := projectInitWorldOf(t, tree, "")
			f.Publishers = given
			f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
			root := w.Seed("own", map[string]string{ownAt: ownText})
			joins(w, root)
			servedBy(w, root, "other", "1.0.0", "other")
			return bringing{w: w, root: root, tree: tree, source: f.Source, hash: f.ContentHash, ver: f.Version, change: func(t *testing.T) *coreapi.Change {
				t.Helper()
				l := coreapi.Lines{Command: "gragas init --kind project", Applies: initApplies, Who: "gragas init", Line: spaced}
				ch, err := coreapi.InitProject(w.Ports(), root, f, l, "run-1", "v0.0.0-test")
				if err != nil {
					t.Fatal(err)
				}
				return ch
			}}
		},
		"upgrade": func(t *testing.T) bringing {
			t.Helper()
			ships := func(files map[string]string) {
				shipsPlugin(t, files, "standin", places, mergesOwn()...)
				files["presets/standin/standin.conf"] = placedText
			}
			u := codeMove{now: []bookCheck{birch}, spoil: ships}.project(t)
			u.files[ownAt] = ownText
			seeds := u.plant
			u.plant = func(t *testing.T, w *porttest.World, p *porttest.StandinPlugin) {
				t.Helper()
				seeds(t, w, p)
				joins(w, rootOf(t, w))
			}
			u.ask = func(a *coreapi.ProjectAsk) { a.Line = spaced }
			w := upWorld(t, u)
			tree := withChecks(t, upRelease(t, "1.2.0"), birch)
			ships(tree)
			return bringing{w: w, root: rootOf(t, w), tree: tree, source: upFrom, hash: porttest.TreeSum(tree), ver: "1.2.0", change: func(t *testing.T) *coreapi.Change {
				t.Helper()
				ch, refusal, err := coreapi.Upgrade(t.Context(), w.Ports(),
					model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "run-1"},
					coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Publishers: given, Project: u.asked(w)})
				if err != nil || refusal != nil {
					t.Fatalf("Upgrade: %+v, %v", refusal, err)
				}
				return ch
			}}
		},
	}
}

// TestAPlanAsksForThePublisherAndThenForThePlugins: a plan to a release with a
// check by a publisher the project has not said yes to, whose plugins this
// machine has not approved, asks for the publisher first and for the plugins
// after that. Neither yes stands for the other: with one of the two the apply
// writes no pin, no placed file and no approval, and with both it is done.
//
// Risk: an approval of plugins read as a yes to a publisher, or a publisher
// recorded by a run that then stops. Planted: the two asked the other way round,
// and either one passed over.
func TestAPlanAsksForThePublisherAndThenForThePlugins(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		given    []string
		approved bool
		word     model.Word
	}{
		"neither":             {word: model.Refused},
		"the plugins alone":   {approved: true, word: model.Refused},
		"the publisher alone": {given: []string{"birch"}, word: model.NotReady},
		"both":                {given: []string{"birch"}, approved: true, word: model.Done},
	} {
		for command, bring := range checkedBringers(c.given) {
			t.Run(name+"/"+command, func(t *testing.T) {
				t.Parallel()
				b := bring(t)
				if c.approved {
					approvesShipped(b.w, b.tree)
				}
				approvals := len(b.w.Approvals())
				was, _ := b.w.File(b.root, pinFile)
				want := map[model.Word]string{
					model.Refused:  map[string]string{"init": initApplies, "upgrade": "gragas upgrade --apply"}[command] + " --publisher birch",
					model.NotReady: b.line(t),
				}[c.word]
				ch := b.change(t)
				ch.Preview(t.Context())
				if why, next, advice := ch.Unanswered(); next != want || advice || (why == "") != (want == "") {
					t.Errorf("the plan is unanswered for %q, then %q (advice %v); want %q", why, next, advice, want)
				}
				done := b.change(t).Apply(t.Context(), "")
				if done.Word != c.word || !strings.Contains(said(done.Refusal), want) {
					t.Fatalf("the apply ends %q, %q, %v; want %q on %q", done.Word, said(done.Refusal), done.Cause, c.word, want)
				}
				if c.word == model.Done {
					if got := publishersIn(t, b.w, b.root); got != "birch" {
						t.Errorf("the pin takes checks by %q, want birch", got)
					}
					if text, _ := b.w.File(b.root, placedAt); text != joined {
						t.Errorf("%s is %q, want %q", placedAt, text, joined)
					}
					return
				}
				if is, _ := b.w.File(b.root, pinFile); is != was {
					t.Errorf("the pin was written:\n%s", is)
				}
				b.untouched(t, approvals)
			})
		}
	}
}

// TestAReleaseMovedAfterItsPlanWantsItsOwnApproval: a tag that moves between the
// plan and the apply, to a tree whose plugin is another, ends the apply not ready
// on the line of the release as it is now, with its content hash and its digest.
// The approval of the plugins the plan showed doesn't cover it, and nothing is
// written.
//
// Risk: a plugin nobody was shown, run on the yes to the one before it. Planted:
// the line made of the release as the plan read it, and the approvals looked up
// by name and version.
func TestAReleaseMovedAfterItsPlanWantsItsOwnApproval(t *testing.T) {
	t.Parallel()
	for command, bring := range bringersOf("", "", true) {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			b := bring(t, map[string]string{ownAt: ownText})
			shown := b.line(t)
			first := b.change(t)
			first.Preview(t.Context())
			if _, next, _ := first.Unanswered(); next != shown {
				t.Fatalf("the plan goes on with %q, want %q", next, shown)
			}
			approvesShipped(b.w, b.tree)
			approvals := len(b.w.Approvals())
			second := b.change(t)
			second.Preview(t.Context())
			if why, next, _ := second.Unanswered(); why != "" {
				t.Fatalf("the plan over approved plugins is unanswered for %q, then %q", why, next)
			}

			moved := b
			moved.tree = maps.Clone(b.tree)
			shipsPlugin(t, moved.tree, "standin", places, append(mergesOwn(), `"tool_versions": ">=1.0.0 <2.0.0"`, `"tool_versions": ">=1.0.0 <3.0.0"`,
				`"versions": ">=1.0.0 <2.0.0"`, `"versions": ">=1.0.0 <3.0.0"`)...)
			moved.hash = b.w.SeedAnnotatedRelease(b.source, "v"+b.ver, "fixture-parent", moved.tree)
			now := moved.line(t)
			if was, is := strings.Fields(shown), strings.Fields(now); moved.hash == b.hash || was[len(was)-1] == is[len(is)-1] {
				t.Fatalf("the release did not move in both its hash and its plugins:\n%s\n%s", shown, now)
			}
			done := b.change(t).Apply(t.Context(), "")
			if done.Word != model.NotReady || done.Refusal == nil || done.Refusal.Hint() != now {
				t.Errorf("the apply ends %q, %q, %v; want not ready on %q", done.Word, said(done.Refusal), done.Cause, now)
			}
			if steps := said(done.Refusal); strings.Contains(steps, b.hash) {
				t.Errorf("the apply still names the release as it was:\n%s", steps)
			}
			b.untouched(t, approvals)
			if text, _ := b.w.File(b.root, pinFile); strings.Contains(text, moved.hash) {
				t.Errorf("the pin took the release that moved:\n%s", text)
			}
		})
	}
}
