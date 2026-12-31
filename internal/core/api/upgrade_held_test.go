package coreapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUpgradeLeavesAStricterAndANewRuleWaiting: the plan says each with what
// is in force and what waits, and the yes writes a row of the lock for each;
// a raise then takes one rule's row, and refuses a rule of which nothing
// waits. Risk: a release turns a build red that was green, or a rule nobody
// raised does.
func TestAnUpgradeLeavesAStricterAndANewRuleWaiting(t *testing.T) {
	t.Parallel()
	u, to := upgradeThatWaits(t)
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		joins(w, rootOf(t, w))
		approvesShipped(w, to)
	}

	w := upWorld(t, u)
	ch := planned(t, w, u)
	out, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	var said []string
	for _, s := range out.Plan.Sections {
		if s.Title == "Rules that wait" {
			said = s.Lines
		}
	}
	want := []string{
		"stricter: std.errors.1 (standin max-std.errors.1) stays at error 10; error 9 waits",
		"new: std.errors.2 (standin max-std.errors.2) waits; the release holds it at error 9",
		"new: std.errors.3 (standin max-std.errors.3) waits; the release holds it at error 9",
	}
	if len(said) < len(want) || !slices.Equal(said[:len(want)], want) {
		t.Fatalf("the plan says %q, want %q first", said, want)
	}
	done := ch.Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
	}
	var lock model.LockRecord
	if err := json.Unmarshal([]byte(upFiles(w)[upLock]), &lock); err != nil {
		t.Fatal(err)
	}
	if len(lock.Waits) != 3 || lock.Waits[0].Held == nil || lock.Waits[1].Held != nil || lock.Waits[2].Held != nil {
		t.Errorf("the lock holds %+v", lock.Waits)
	}
	raisesTheStricter(t, w, u)
}

// upgradeThatWaits is a project at 1.3.0 whose next release makes one rule's
// limit stricter and binds two rules anew, and that release's files. Its plant
// is the caller's.
func upgradeThatWaits(t *testing.T, more ...func(rule map[string]any)) (upProject, map[string]string) {
	t.Helper()
	const before, after = "the lines of 1.3.0\n", "the lines of 1.4.0\n"
	bind := func(files map[string]string) {
		var book map[string]any
		if err := json.Unmarshal([]byte(files["rulebook.json"]), &book); err != nil {
			t.Fatal(err)
		}
		limit, added := 10, strings.Contains(files["package.json"], "1.4.0")
		if added {
			limit = 9
		}
		for _, r := range book["book"].(map[string]any)["rules"].([]any) {
			rule := r.(map[string]any)
			// 1.4.0 puts std.errors.3 under the subject a line of take names
			if added && rule["id"] == "std.errors.3" {
				rule["tags"] = []any{map[string]any{"dimension": "subject", "tag": "subject.wraps"}}
			}
			if rule["id"] == "std.errors.1" || rule["id"] == "std.errors.3" || added && rule["id"] == "std.errors.2" {
				rule["bindings"] = []any{map[string]any{"tool": "standin", "target": "source", "key": "max-" + rule["id"].(string),
					"value": limit, "severity": "error", "rung": 1, "run_point": "commit"}}
			}
			for _, change := range more {
				change(rule)
			}
		}
		out, err := json.Marshal(book)
		if err != nil {
			t.Fatal(err)
		}
		files["rulebook.json"] = string(out)
	}
	u := upProject{lists: []string{"1.3.0", "1.4.0"}, pin: "1.3.0", lock: "1.3.0", spoil: mergesOwn(), ships: bind,
		places: map[string]string{"1.3.0": before, "1.4.0": after}, files: map[string]string{placedAt: before}}
	u.files[pinFile] = strings.Replace(upPin("1.3.0"), `"part:base"`, `"part:std"`, 1)
	u.files[pinFile] = strings.Replace(u.files[pinFile], `"version": "1.3.0"`,
		`"version": "1.3.0",
      "take": [{"rule": "std.errors.1"}, {"rule": "std.errors.2"}, {"subject": "wraps"}]`, 1)
	to := u.release(t, "1.4.0")
	r := u.release(t, "1.3.0")
	u.files[upLock] = holding(upLockOf("1.3.0", porttest.TreeSum(r), r), before)
	return u, to
}

// TestAHeldRuleIsBuiltForThePlacesThePinNamesNow: an upgrade leaves a rule
// whose entry a place fills waiting, the pin then moves the place, and the
// next build holds the old value in the new one. Risk: the held rule looks
// where no code is, and reports nothing.
func TestAHeldRuleIsBuiltForThePlacesThePinNamesNow(t *testing.T) {
	t.Parallel()
	u, to := upgradeThatWaits(t, func(rule map[string]any) {
		if rule["id"] == "std.errors.1" {
			b := rule["bindings"].([]any)[0].(map[string]any)
			b["options"], b["fills"] = map[string]any{"depth": b["value"], "in": nil}, map[string]any{"/in": "src"}
		}
	})
	placed := func(at string) string {
		return strings.Replace(u.files[pinFile], `"version": "1.3.0"`, `"places": {"src": ["`+at+`"]},
      "version": "1.3.0"`, 1)
	}
	u.files[pinFile] = placed("src/**")
	built := &buildsSeen{}
	u.ask = func(a *coreapi.ProjectAsk) { built.Plugins, a.Plugins.Plugins = a.Plugins.Plugins, built }
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		joins(w, rootOf(t, w))
		approvesShipped(w, to)
	}
	w := upWorld(t, u)
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Vocabulary.Places = []model.Place{{ID: "src", Shape: "paths", Example: `["src/**"]`}}
		return book, ok
	})
	if done := planned(t, w, u).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
	}
	pinned := upFiles(w)[pinFile]
	if !strings.Contains(pinned, `"src/**"`) {
		t.Fatalf("the pin names no place: %s", pinned)
	}
	files := upFiles(w)
	maps.DeleteFunc(files, func(_, text string) bool { return text == "" })
	files[".git"], files[pinFile] = "gitdir: elsewhere\n", strings.Replace(pinned, `"src/**"`, `"lib/**"`, 1)
	w.Seed(upRepo, files)
	built.options = nil
	ch, refused, err := coreapi.Raise(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas raise std.errors.2", Applies: "gragas raise std.errors.2 --apply", Who: testWho, Run: "r2"},
		coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)}, "std.errors.2")
	if refused != nil || err != nil {
		t.Fatalf("got %+v, %v; want a change", refused, err)
	}
	if out, ok := ch.Preview(t.Context()); !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	if want := []string{`{"depth":10,"in":["lib/**"]}`}; !slices.Equal(slices.Compact(built.options), want) {
		t.Errorf("max-std.errors.1 was built with %v, want %v", built.options, want)
	}
}

// buildsSeen opens plugins as they are, and keeps the options each build of
// max-std.errors.1 was asked for.
type buildsSeen struct {
	port.Plugins
	options []string
}

func (b *buildsSeen) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	p, err := b.Plugins.Open(ctx, root, ref)
	if err != nil {
		return nil, err
	}
	return seenBuild{p, b}, nil
}

type seenBuild struct {
	port.Plugin
	seen *buildsSeen
}

func (s seenBuild) Build(ctx context.Context, in plugin.BuildRequest) (plugin.BuildResponse, error) {
	for _, p := range in.Packages {
		for _, e := range p.Entries {
			if e.Key != "max-std.errors.1" {
				continue
			}
			text, err := canon.Encode(e.Options, canon.Canonical)
			if err != nil {
				return plugin.BuildResponse{}, err
			}
			s.seen.options = append(s.seen.options, string(text))
		}
	}
	return s.Plugin.Build(ctx, in)
}

// oldRanksNothing opens a release's bundles as they are, and the project's own
// plugin of the tool standin as one that ranks nothing.
type oldRanksNothing struct{ port.Plugins }

func (o oldRanksNothing) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	p, err := o.Plugins.Open(ctx, root, ref)
	if err == nil && ref.Name == "standin" {
		return noRank{p}, nil
	}
	return p, err
}

type noRank struct{ port.Plugin }

func (noRank) Rank(context.Context, plugin.RankRequest) (plugin.RankResponse, error) {
	return plugin.RankResponse{}, errors.New("this plugin ranks nothing")
}

// TestAnUpgradeRanksByTheNewReleasesPlugins: the values are compared by the
// plugins the next release ships, so the plan is made where the project's own
// cannot compare them; with one of them not approved yet none is opened, and the
// plan still says what it places. Risk: the plugins an upgrade would replace
// stop it.
func TestAnUpgradeRanksByTheNewReleasesPlugins(t *testing.T) {
	t.Parallel()
	for name, approved := range map[string]bool{"its own plugin cannot rank": true, "a new plugin waits for its yes": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u, to := upgradeThatWaits(t)
			u.ask = func(a *coreapi.ProjectAsk) { a.Plugins.Plugins = oldRanksNothing{a.Plugins.Plugins} }
			u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
				t.Helper()
				joins(w, rootOf(t, w))
				if approved {
					approvesShipped(w, to)
				}
			}
			w := upWorld(t, u)
			out, ok := planned(t, w, u).Preview(t.Context())
			if !ok {
				t.Fatalf("the plan was not made: %+v", out)
			}
			said := slices.ContainsFunc(out.Plan.Sections, func(s model.Section) bool {
				return s.Title == "Rules that wait" && strings.HasPrefix(s.Lines[0], "stricter: std.errors.1 ")
			})
			if said != approved {
				t.Errorf("the plan's rows are said: %v, in %+v", said, out.Plan.Sections)
			}
		})
	}
}

// raisesTheStricter raises std.errors.1 alone, after a refusal for a rule of
// which nothing waits.
func raisesTheStricter(t *testing.T, w *porttest.World, u upProject) {
	t.Helper()
	raising := func(rule string) (*coreapi.Change, *model.Refusal, error) {
		return coreapi.Raise(t.Context(), w.Ports(), model.ChangeAsk{Command: "gragas raise " + rule, Applies: "gragas raise " + rule + " --apply", Who: testWho, Run: "r1"},
			coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)}, rule)
	}
	if _, refused, err := raising("std.errors.4"); err != nil || refused == nil || !strings.Contains(refused.Observed(), "nothing of rule std.errors.4 waits") {
		t.Fatalf("got %+v, %v; want a refusal", refused, err)
	}
	ch, refused, err := raising("std.errors.1")
	if refused != nil || err != nil {
		t.Fatalf("got %+v, %v; want a change", refused, err)
	}
	written := upFiles(w)[upLock]
	out, ok := ch.Preview(t.Context())
	if !ok || upFiles(w)[upLock] != written {
		t.Fatalf("the plan was not made, or it wrote: %+v", out)
	}
	var said []string
	for _, s := range out.Plan.Sections {
		if s.Title == "Raised" {
			said = s.Lines
		}
	}
	if len(said) != 1 || said[0] != "std.errors.1 (standin max-std.errors.1): from error 10 to error 9" {
		t.Errorf("the plan says %q", said)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the raise ended %+v (%v)", done, done.Refusal)
	}
	var lock model.LockRecord
	if err := json.Unmarshal([]byte(upFiles(w)[upLock]), &lock); err != nil {
		t.Fatal(err)
	}
	if len(lock.Waits) != 2 || lock.Waits[0].Rule != "std.errors.2" {
		t.Errorf("the lock holds %+v waiting", lock.Waits)
	}
}
