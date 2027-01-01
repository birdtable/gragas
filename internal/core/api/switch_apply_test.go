package coreapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	swSource = "/globex-versions"
	// swMap is the rule map the rulebook left publishes toward the target: one
	// rule kept under its id, one under another, and one nothing arrives at.
	swMap = `{"format": 1, "toward": "globex", "rows": [
  {"left": "std.errors.1", "arrived": "std.errors.1", "mark": "kept", "reason": "the same"},
  {"left": "std.errors.2", "arrived": "std.errors.20", "mark": "kept", "reason": "the same"},
  {"left": "std.errors.3", "mark": "none", "reason": "it has none"}]}` + "\n"
)

// swProject is a project locked at release 1.0.0 of the stand-in, for a switch
// to release 2.0.0 of globex, which holds std.errors.2 as std.errors.20 and
// std.errors.3 as std.errors.30: a number the map gives nothing to is no
// rule of the target either.
type swProject struct {
	unmapped  bool   // the rulebook left publishes no map
	withdrawn string // the target's list, noneOut when ""
	holds     string // the target's version, 2.0.0 when ""
	version   string // the version asked for, the target's when ""
	hash      string // the content hash given, the target's own when ""
	run       string // the run's id, "run-1" when ""
	files     map[string]string
	ships     func(files map[string]string) // adds files to both releases
	target    func(files map[string]string)
	ask       func(a *coreapi.SwitchAsk)
	plant     func(w *porttest.World)
}

// at is the target's version.
func (s swProject) at() string {
	if s.holds == "" {
		return "2.0.0"
	}
	return s.holds
}

// baselinesFile is where the project keeps its record of old findings.
const baselinesFile = ".gragas/baseline.jsonl"

// swBaselines is a record of old findings, one row for each of rules.
func swBaselines(t *testing.T, rules ...string) string {
	t.Helper()
	have := project.WeakerRecord{FindingTools: []string{"standin"}}
	for _, rule := range rules {
		have.Findings = append(have.Findings, model.BaselineRow{Count: 3, Path: "a.go", Rule: rule, Tool: "standin"})
	}
	data, err := project.RenderWeakerRecord(have)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// left is the release the project leaves, and arrived the one it goes to.
func (s swProject) left(t *testing.T) map[string]string {
	t.Helper()
	files := upRelease(t, "1.0.0")
	files[format.RulebookFile] = withThePart(t, files[format.RulebookFile])
	if !s.unmapped {
		files["rulemap/globex.json"] = swMap
	}
	if s.ships != nil {
		s.ships(files)
	}
	return files
}

func (s swProject) arrived(t *testing.T) map[string]string {
	t.Helper()
	files := upRelease(t, s.at())
	b := withThePart(t, files[format.RulebookFile])
	for old, now := range map[string]string{`"name": "fixture-parent"`: `"name": "globex"`, `"name":"fixture-parent"`: `"name":"globex"`, `"id": "std.errors.2"`: `"id": "std.errors.20"`, `"id": "std.errors.3"`: `"id": "std.errors.30"`} {
		b = strings.ReplaceAll(b, old, now)
	}
	files[format.RulebookFile] = b
	if s.ships != nil {
		s.ships(files)
	}
	if s.target != nil {
		s.target(files)
	}
	return files
}

// world is the project with both sources, the releases cache holding the one
// it leaves.
func (s swProject) world(t *testing.T) *porttest.World {
	t.Helper()
	left := s.left(t)
	sum := porttest.TreeSum(left)
	files := map[string]string{pinFile: skippedPin("1.0.0", skipLine("std.errors.2", "internal/legacy"), skipLine("std.errors.3", "internal/legacy")),
		upLock: upLockOf("1.0.0", sum, left), baselinesFile: swBaselines(t, "std.errors.1", "std.errors.2", "std.errors.3")}
	maps.Copy(files, s.files)
	w := upWorld(t, upProject{pin: "1.0.0", files: files, plant: func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		w.SeedFolderRelease(upFrom, "v1.0.0", left)
		w.SeedFolderRelease(swSource, "v"+s.at(), s.arrived(t))
		list := s.withdrawn
		if list == "" {
			list = noneOut
		}
		w.CommitTip(swSource, "withdrawn.json", jsonLine(list))
		if s.plant != nil {
			s.plant(w)
		}
	}})
	fetchedInto(t, w, sum)
	return w
}

// over asks for the switch of s in w, through the ports p.
func (s swProject) over(t *testing.T, p port.Ports, w *porttest.World) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	version, hash, run := s.version, s.hash, s.run
	if version == "" {
		version = s.at()
	}
	if hash == "" {
		hash = porttest.TreeSum(s.arrived(t))
	}
	if run == "" {
		run = "run-1"
	}
	ask := upProject{}.asked(w)
	ask.Files.Baselines = baselinesFile
	sa := coreapi.SwitchAsk{Start: upRepo, PinFile: pinFile, Rulebook: "globex", Source: swSource, Version: version, ContentHash: hash, Project: ask}
	if s.ask != nil {
		s.ask(&sa)
	}
	return coreapi.Switch(t.Context(), p, model.ChangeAsk{Command: "gragas switch", Applies: "gragas switch --apply", Who: testWho, Run: run}, sa)
}

// change is the switch of s in w, which must be one to make, given the name it
// asks for.
func (s swProject) change(t *testing.T, w *porttest.World) *coreapi.Change {
	t.Helper()
	ch, r, err := s.over(t, w.Ports(), w)
	if r != nil || err != nil {
		t.Fatalf("got %s, %v; want a change", said(r), err)
	}
	ch.Confirm("globex")
	return ch
}

// swFiles is each file of the project's .gragas folder a switch may write.
func swFiles(w *porttest.World) map[string]string {
	out := upFiles(w)
	for _, p := range []string{baselinesFile, ".gragas/.gitattributes", ".gragas/.gitignore"} {
		out[p], _ = w.File(upRepo, p)
	}
	return out
}

// swPin is the pin after the switch, with skips as its lines of skip.
func swPin(skips ...string) string {
	pin := strings.Replace(skippedPin("2.0.0", skips...), `"fixture-parent"`, `"globex"`, 1)
	return strings.Replace(pin, `"`+upFrom+`"`, `"`+swSource+`"`, 1)
}

// swPaired is pin with the one pair the map of swMap gives.
func swPaired(pin string) string {
	return strings.Replace(pin, "\n  ]\n}", "\n  ],\n  \"same\": [\n    {\n      \"old\": \"std.errors.2\",\n      \"new\": \"std.errors.20\"\n    }\n  ]\n}", 1)
}

// swLock is the lock after the switch, its provenance naming the map by.
func swLock(t *testing.T, s swProject, by string) string {
	t.Helper()
	to := s.arrived(t)
	lock := strings.Replace(upLockOf("2.0.0", porttest.TreeSum(to), to), `"release":"fixture-parent"`, `"release":"globex"`, 1)
	return strings.Replace(lock, `"release":"globex"`, `"provenance":{"from":{"release":"fixture-parent","version":"1.0.0"},"map":"`+by+`","on":"2026-11-22","to":{"release":"globex","version":"2.0.0"}},"release":"globex"`, 1)
}

// TestASwitchWritesTheMoveAndItsYes: the yes writes the pin at the target with
// each pair a rule map gives, every skip and baseline of a paired rule as it was,
// a skip nothing arrives at as it was and its baseline dropped, the lock with where the project
// came from and whose map it read, the state file, and one line of the project's
// history; a second switch is refused, as the project is there.
//
// Risk: a pin of one rulebook beside a lock of another, or a move with no record.
func TestASwitchWritesTheMoveAndItsYes(t *testing.T) {
	t.Parallel()
	s := swProject{}
	w := s.world(t)
	ch := s.change(t, w)
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	got := swFiles(w)
	for file, want := range map[string]string{
		pinFile:       swPaired(swPin(skipLine("std.errors.2", "internal/legacy"), skipLine("std.errors.3", "internal/legacy"))),
		upLock:        swLock(t, s, "fixture-parent"),
		baselinesFile: swBaselines(t, "std.errors.1", "std.errors.2"),
	} {
		if got[file] != want {
			t.Errorf("%s is\n%s\nwant\n%s", file, got[file], want)
		}
	}
	if !strings.Contains(got[upState], swSource) {
		t.Errorf("the state file does not name the source read:\n%s", got[upState])
	}
	h := got[format.ProjectHistoryFile]
	if strings.Count(h, "\n") != 1 || !strings.Contains(h, `"entity":"release:globex@2.0.0"`) || !strings.Contains(h, `"kind":"switch"`) || !strings.Contains(h, `"who":"`+testWho+`"`) {
		t.Errorf("the history is\n%s\nwant one line for the switch", h)
	}
	if what, next := ch.Closing(); what != "the project is at release 2.0.0 of globex" || next != "gragas check" {
		t.Errorf("the run closes on %q and %q", what, next)
	}
	if _, r, err := s.over(t, w.Ports(), w); err != nil || r == nil || r.Word() != model.Refused {
		t.Errorf("a second switch = %s, %v; want it refused", said(r), err)
	}
}

// TestASwitchLeavesTheLinesThatAreGone: a switch writes the record with the
// recorded lines that are gone as they were.
// Risk: the list leave prints from is lost at a switch.
func TestASwitchLeavesTheLinesThatAreGone(t *testing.T) {
	t.Parallel()
	const gone = `{"file":"a.go","folder":"","format":1,"kind":"weaker-gone","rule":"std.errors.1","text":"x off","theirs":"\"off\"","tool":"standin"}` + "\n"
	withGone := func(rules ...string) string {
		have, err := project.ParseWeakerRecord(baselinesFile, []byte(swBaselines(t, rules...)+gone))
		if err != nil {
			t.Fatal(err)
		}
		data, err := project.RenderWeakerRecord(have)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	s := swProject{files: map[string]string{baselinesFile: withGone("std.errors.1", "std.errors.2", "std.errors.3")}}
	w := s.world(t)
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	if got, want := swFiles(w)[baselinesFile], withGone("std.errors.1", "std.errors.2"); got != want || !strings.Contains(got, gone) {
		t.Errorf("the record is\n%s\nwant\n%s", got, want)
	}
}

// TestASwitchWithNoMapRekeysNothing: with no rule map every skip stays as it was
// and the baselines file byte for byte, none of them of a number the target uses, and the lock says a preset diff
// and names no rulebook's map.
//
// Risk: a hint written down as a mapping, waiving a rule nobody waived, or a
// debt that no check mentions after the switch.
func TestASwitchWithNoMapRekeysNothing(t *testing.T) {
	t.Parallel()
	// the target uses std.errors.1 for a rule of its own, so none is recorded here
	s := swProject{unmapped: true, files: map[string]string{baselinesFile: swBaselines(t, "std.errors.2", "std.errors.3")}}
	w := s.world(t)
	before := swFiles(w)[baselinesFile]
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	got := swFiles(w)
	if want := swPin(skipLine("std.errors.2", "internal/legacy"), skipLine("std.errors.3", "internal/legacy")); got[pinFile] != want {
		t.Errorf("the pin is\n%s\nwant\n%s", got[pinFile], want)
	}
	if want := swLock(t, s, project.PresetDiff); got[upLock] != want {
		t.Errorf("the lock is\n%s\nwant\n%s", got[upLock], want)
	}
	if before == "" || got[baselinesFile] != before {
		t.Errorf("with no map the baselines file is\n%s\nwant\n%s", got[baselinesFile], before)
	}
}

// TestASwitchAsksForTheTargetsName: an apply with no name, or with another, ends
// refused naming the one it wants, and writes nothing (cli.commands.3).
func TestASwitchAsksForTheTargetsName(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"", "fixture-parent"} {
		s := swProject{}
		w := s.world(t)
		ch := s.change(t, w)
		ch.Confirm(name)
		before := swFiles(w)
		out := ch.Apply(t.Context(), "")
		if out.Word != model.Refused || !strings.Contains(said(out.Refusal), "globex") {
			t.Errorf("confirmed as %q the switch ended %+v (%s), want refused naming globex", name, out, said(out.Refusal))
		}
		if after := swFiles(w); !maps.Equal(after, before) {
			t.Errorf("confirmed as %q the switch wrote: %+v", name, after)
		}
	}
}

// TestASwitchsPlanWritesNothing: the dry run names the source, the fingerprint
// and each file, asks the line of the yes for the target's fingerprint, and
// leaves the project as it was.
func TestASwitchsPlanWritesNothing(t *testing.T) {
	t.Parallel()
	s := swProject{}
	sum := porttest.TreeSum(s.arrived(t))
	var held []string
	s.ask = func(a *coreapi.SwitchAsk) {
		a.HeldLine = func(version, fingerprint string) (string, error) {
			held = append(held, version, fingerprint)
			return "gragas switch --apply", nil
		}
	}
	w := s.world(t)
	ch := s.change(t, w)
	before := swFiles(w)
	shown, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("the plan was not made: %+v", shown)
	}
	if len(held) != 2 || held[0] != "2.0.0" || held[1] != sum {
		t.Errorf("the line to apply was made for %q, want 2.0.0 and %s", held, sum)
	}
	for title, wants := range map[string][]string{
		project.SwitchMap:     {"the rule map fixture-parent publishes toward globex", sum, "read from " + swSource + " after the yes"},
		project.SwitchWritten: {pinFile, upLock, upState, baselinesFile, format.ProjectHistoryFile},
		project.SwitchRekeyed: {"std.errors.20", "std.errors.3"},
	} {
		got := sectionOf(shown.Plan, title)
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("under %q the plan does not say %q:\n%s", title, want, got)
			}
		}
	}
	if after := swFiles(w); !maps.Equal(after, before) {
		t.Errorf("the dry run wrote: %+v", after)
	}
}

// swAsked counts what a switch asks its medium for: lists the times a source
// was asked what it lists, and releases the releases fetched. The copy of the
// release left is held for the first read, the load's, and gone from the cache
// after it when lost is set.
type swAsked struct {
	port.Medium
	lost                   bool
	lists, releases, reads *int
}

func (m swAsked) Versions(ctx context.Context, from string) ([]string, []string, error) {
	*m.lists++
	return m.Medium.Versions(ctx, from)
}

func (m swAsked) Release(ctx context.Context, from, version string) (model.Placed, error) {
	*m.releases++
	return m.Medium.Release(ctx, from, version)
}

func (m swAsked) Held(ctx context.Context, from, version string) (model.Placed, error) {
	if from == upFrom && m.lost {
		if *m.reads++; *m.reads > 1 {
			return model.Placed{}, port.ErrNotFetched
		}
	}
	return m.Medium.Held(ctx, from, version)
}

// swPublishers are n publishers' names, in byte order.
func swPublishers(n int) []string {
	out := make([]string, 0, n)
	for i := range n {
		out = append(out, fmt.Sprintf("birch-%03d", i))
	}
	return out
}

// checkedBy adds to a release a check by each of publishers.
func checkedBy(t *testing.T, publishers ...string) func(files map[string]string) {
	t.Helper()
	return func(files map[string]string) {
		t.Helper()
		var checks []bookCheck
		for i, by := range publishers {
			checks = append(checks, bookCheck{name: fmt.Sprintf("no-dots-%03d", i), publisher: by, text: "b"})
		}
		withChecks(t, files, checks...)
	}
}

// TestASwitchStopsBeforeItWrites: a target its source withdraws or does not
// list, one asked with no content hash, one no pin can name, one that lacks what
// the pin names, and a baselines file laid out by hand each stop the switch with
// the project as it was. A hash that holds nothing and a source with a secret in
// it stop it before the source is asked, and the secret is not said. A release
// left that the cache does not hold is not fetched.
//
// Risk: a login typed as a source is sent to its host, or written into the pin.
func TestASwitchStopsBeforeItWrites(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		s     swProject
		word  model.Word
		says  string
		fetch int
		early bool // no source is asked
		lost  bool // the cache loses the release left once it is loaded
	}{
		"withdrawn": {s: swProject{withdrawn: "format: 1\nwithdrawn:\n  - release: 2.0.0\n    reason: a bad rule\n    date: 2026-11-20\n"},
			word: model.Refused, says: model.HeldText},
		"not listed": {s: swProject{version: "2.1.0"}, word: model.Refused, says: "the source of globex lists no release 2.1.0"},
		"no hash":    {s: swProject{ask: func(a *coreapi.SwitchAsk) { a.ContentHash = "" }}, word: model.Refused, says: "content hash", early: true},
		"a source with a secret": {s: swProject{ask: func(a *coreapi.SwitchAsk) { a.Source = "https://someone:made-up@host.example/r" }},
			word: model.Refused, says: "holds a password in its URL's user part", early: true},
		"a source with a query": {s: swProject{ask: func(a *coreapi.SwitchAsk) { a.Source = "https://host.example/r?key=made-up" }},
			word: model.Refused, says: "holds a query, a fragment or a percent sign", early: true},
		"a source of the repository": {s: swProject{ask: func(a *coreapi.SwitchAsk) { a.Source = "rules" }},
			word: model.Refused, says: "is a folder of the repository", early: true},
		"more publishers than a pin names": {s: swProject{target: checkedBy(t, swPublishers(65)...), ask: func(a *coreapi.SwitchAsk) { a.Publishers = swPublishers(65) }},
			word: model.Refused, says: "a pin names at most 64", fetch: 1},
		"a part it lacks": {s: swProject{target: func(files map[string]string) {
			files[format.RulebookFile] = strings.ReplaceAll(files[format.RulebookFile], `"slug": "base"}`, `"slug": "other"}`)
		}}, word: model.NotReady, says: "release 2.0.0 of globex cannot judge the project: not ready: " + pinFile + " names base", fetch: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := c.s.world(t)
			before := swFiles(w)
			var lists, n, reads int
			p := w.Ports()
			p.Medium = swAsked{Medium: p.Medium, lost: c.lost, lists: &lists, releases: &n, reads: &reads}
			ch, r, err := c.s.over(t, p, w)
			if ch != nil || err != nil || r == nil || r.Word() != c.word || !strings.Contains(r.Observed(), c.says) {
				t.Fatalf("got a change %t, %s, %v; want %s saying %q", ch != nil, said(r), err, c.word, c.says)
			}
			if n != c.fetch || (lists == 0) != c.early {
				t.Errorf("the medium was asked for %d lists and %d releases, want %d releases and no list: %v", lists, n, c.fetch, c.early)
			}
			secret := strings.Contains(c.says, "holds a")
			// the release is never read, so it may be private: its reason is held back
			if got := said(r); strings.Contains(got, "a bad rule") || strings.Contains(got, "made-up") || secret != strings.Contains(got, "write an ssh:// source with no secret in it") {
				t.Errorf("the stop says the secret, or not what to write instead: %s", got)
			}
			if after := swFiles(w); !maps.Equal(after, before) {
				t.Errorf("the stopped switch wrote: %+v", after)
			}
		})
	}
}

// TestASwitchOverARecordThatDoesNotReadIsNotReady: a record of old findings
// with a line that does not read ends the switch not ready, and nothing is
// written. Risk: a record written anew without the findings it held.
func TestASwitchOverARecordThatDoesNotReadIsNotReady(t *testing.T) {
	t.Parallel()
	s := swProject{files: map[string]string{baselinesFile: "{}\n"}}
	w := s.world(t)
	before := swFiles(w)
	ch, r, err := s.over(t, w.Ports(), w)
	if ch != nil || r != nil || !errors.Is(err, coreapi.ErrNotReady) {
		t.Fatalf("got a change %t, %s, %v; want not ready", ch != nil, said(r), err)
	}
	if after := swFiles(w); !maps.Equal(after, before) {
		t.Errorf("the stopped switch wrote: %+v", after)
	}
}

// TestASwitchFetchesNoReleaseItLeaves: a release left whose copy the cache loses
// after the project was loaded ends the switch not ready, and is not fetched.
//
// Risk: a rule map or a rule of a copy fetched anew stands for the one the
// project was judged at.
func TestASwitchFetchesNoReleaseItLeaves(t *testing.T) {
	t.Parallel()
	s := swProject{}
	w := s.world(t)
	before := swFiles(w)
	var lists, releases, reads int
	p := w.Ports()
	p.Medium = swAsked{Medium: p.Medium, lost: true, lists: &lists, releases: &releases, reads: &reads}
	ch, r, err := s.over(t, p, w)
	if ch != nil || r != nil || !errors.Is(err, coreapi.ErrNotReady) || !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("got a change %t, %s, %v; want not ready, the release not fetched", ch != nil, said(r), err)
	}
	if reads < 2 || lists+releases != 0 {
		t.Errorf("after %d reads of the copy the medium was asked for %d lists and %d releases, want none", reads, lists, releases)
	}
	if after := swFiles(w); !maps.Equal(after, before) {
		t.Errorf("the stopped switch wrote: %+v", after)
	}
}

// TestASwitchNamesNoPackageOfTheRulebookItLeaves: a project that read the
// release left from an installed package has a lock that names no package after
// the switch.
//
// Risk: the target is read from the package of another rulebook.
func TestASwitchNamesNoPackageOfTheRulebookItLeaves(t *testing.T) {
	t.Parallel()
	s := swProject{}
	left := s.left(t)
	s.files = map[string]string{upLock: strings.Replace(upLockOf("1.0.0", porttest.TreeSum(left), left), `"package":""`, `"package":"node_modules/fixture-parent"`, 1)}
	w := s.world(t)
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	if got, want := swFiles(w)[upLock], swLock(t, s, "fixture-parent"); got != want {
		t.Errorf("the lock is\n%s\nwant\n%s", got, want)
	}
}

// TestASwitchWithACheckNoOneSaidYesToWritesNothing: the apply of a switch whose
// target holds a check by a publisher nobody said yes to is refused with the
// project as it was, and with the yes the pin names the publisher.
//
// Risk: checker code of a new rulebook runs with nobody asked.
func TestASwitchWithACheckNoOneSaidYesToWritesNothing(t *testing.T) {
	t.Parallel()
	s := swProject{target: checkedBy(t, "birch")}
	w := s.world(t)
	before := swFiles(w)
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Refused || !strings.Contains(said(out.Refusal), "birch") {
		t.Errorf("the switch ended %+v (%s), want refused naming birch", out, said(out.Refusal))
	}
	if after := swFiles(w); !maps.Equal(after, before) {
		t.Errorf("the refused switch wrote: %+v", after)
	}
	s.run, s.ask = "run-2", func(a *coreapi.SwitchAsk) { a.Publishers = []string{"birch"} }
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("with the yes the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	if got := publishersIn(t, w, rootOf(t, w)); got != "birch" {
		t.Errorf("the pin names the publishers %q, want birch", got)
	}
}

// TestASwitchWritesOverNoEdit: a file the yes writes that a person changed while
// the target's source was read ends the run refused, naming the file, with
// nothing written. Planted: the digests taken after the source is read.
func TestASwitchWritesOverNoEdit(t *testing.T) {
	t.Parallel()
	for _, file := range []string{pinFile, upLock, upState, baselinesFile} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			s := swProject{}
			w := s.world(t)
			armed, edited := false, ""
			s.ask = func(a *coreapi.SwitchAsk) {
				open := a.Project.OpenHistory
				// the history is asked about the state file as the source is read
				a.Project.OpenHistory = func() (port.History, error) {
					if armed && edited == "" {
						was, _ := w.File(upRepo, file)
						edited = was + "\n"
						if err := w.Ports().Writer.Replace(upRepo, file, []byte(edited)); err != nil {
							return nil, err
						}
					}
					return open()
				}
			}
			ch := s.change(t, w)
			before := swFiles(w)
			armed = true
			out := ch.Apply(t.Context(), "")
			if edited == "" {
				t.Fatal("no edit was made while the source was read")
			}
			if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), file) {
				t.Errorf("the switch ended %+v (%s), want it refused over %s", out, said(out.Refusal), file)
			}
			before[file] = edited
			if after := swFiles(w); !maps.Equal(after, before) {
				t.Errorf("a refused switch wrote: %+v", after)
			}
		})
	}
}

// TestASwitchAnotherRunMadeFirstIsDone: a project switched between the plan and
// the lock is done with nothing to do, and no second line of history.
func TestASwitchAnotherRunMadeFirstIsDone(t *testing.T) {
	t.Parallel()
	s := swProject{}
	w := s.world(t)
	first := s.change(t, w)
	s.run = "run-2"
	second := s.change(t, w)
	if out := first.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the first switch ended %+v, want done", out)
	}
	before := swFiles(w)
	if out := second.Apply(t.Context(), ""); out.Word != model.Done || !out.Nothing {
		t.Errorf("the second switch ended %+v (%s), want done with nothing to do", out, said(out.Refusal))
	}
	if after := swFiles(w); !maps.Equal(after, before) {
		t.Errorf("the second switch wrote: %+v", after)
	}
}

// killed is what a killingChange panics with: the process dying there.
type killed struct{}

// killingJournal begins runs that panic once left of their writes have landed.
type killingJournal struct {
	port.FileJournal
	left *int
}

func (k killingJournal) Begin(r model.Root, run string, extra []byte) (port.FileChange, error) {
	ch, err := k.FileJournal.Begin(r, run, extra)
	if err != nil {
		return nil, err
	}
	return killingChange{FileChange: ch, left: k.left}, nil
}

type killingChange struct {
	port.FileChange
	left *int
}

func (k killingChange) Replace(p string, data []byte, holds string) error {
	return k.tick(k.FileChange.Replace(p, data, holds))
}

func (k killingChange) Append(p string, data []byte) error {
	return k.tick(k.FileChange.Append(p, data))
}

func (k killingChange) Remove(p string) error {
	return k.tick(k.FileChange.Remove(p))
}

func (k killingChange) tick(err error) error {
	if err != nil {
		return err
	}
	if *k.left--; *k.left == 0 {
		panic(killed{})
	}
	return nil
}

// killedAt applies the switch of s in w, killed once n of its files are written,
// and says whether it got that far.
func (s swProject) killedAt(t *testing.T, w *porttest.World, n int) (died bool) {
	t.Helper()
	p, left := w.Ports(), n
	p.FileJournal = killingJournal{FileJournal: p.FileJournal, left: &left}
	ch, r, err := s.over(t, p, w)
	if r != nil || err != nil {
		t.Fatalf("got %s, %v; want a change", said(r), err)
	}
	ch.Confirm("globex")
	defer func() {
		v := recover()
		if v == nil {
			return
		}
		if v != (killed{}) {
			panic(v)
		}
		w.Kill(upRepo)
		died = true
	}()
	ch.Apply(t.Context(), "")
	return false
}

// TestAKilledSwitchIsRolledBack: a switch killed after any one of its writes
// leaves a run the next one rolls back to the files as they were, never a pin of
// one rulebook beside a lock of another, and then the switch is made whole.
//
// Risk: half a switch left for check to read (store.consistency.4).
func TestAKilledSwitchIsRolledBack(t *testing.T) {
	t.Parallel()
	whole := swProject{}
	at := whole.world(t)
	if out := whole.change(t, at).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v, want done", out)
	}
	want, deaths := swFiles(at), 0
	for n := 1; ; n++ {
		s := swProject{}
		w := s.world(t)
		before := swFiles(w)
		if !s.killedAt(t, w, n) {
			break
		}
		deaths++
		if maps.Equal(swFiles(w), before) {
			t.Fatalf("killed after %d writes the project is as it was: nothing was written", n)
		}
		if got, err := coreapi.JournalRecover(t.Context(), w.Ports(), upRepo, coreapi.RecoverAsk{Run: "run-r"}); err != nil || got.Word != model.Done || len(got.Recovered) != 1 {
			t.Fatalf("killed after %d writes, the recovery is %+v, %v", n, got, err)
		}
		if after := swFiles(w); !maps.Equal(after, before) {
			t.Errorf("killed after %d writes and recovered, the project holds %+v", n, after)
		}
		s.run = "run-2"
		if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
			t.Errorf("killed after %d writes, the next switch ended %+v (%s), want done", n, out, said(out.Refusal))
		}
		if after := swFiles(w); !maps.Equal(after, want) {
			t.Errorf("killed after %d writes, the next switch left %+v", n, after)
		}
	}
	// the two files for git, the state file, the baselines, the pin, the lock and
	// the history
	if deaths != 7 {
		t.Errorf("the switch was killed after each of %d writes, want 7", deaths)
	}
}

// TestAKilledSwitchKeepsAPersonsEdit: a file changed by hand after the switch
// that wrote it was killed is not overwritten by the recovery: the next run ends
// failed and the run stays open.
func TestAKilledSwitchKeepsAPersonsEdit(t *testing.T) {
	t.Parallel()
	s := swProject{}
	w := s.world(t)
	before := swFiles(w)[pinFile]
	for n := 1; ; n++ {
		w = s.world(t)
		if !s.killedAt(t, w, n) {
			t.Fatal("no write of the switch is the pin's")
		}
		if swFiles(w)[pinFile] != before {
			break
		}
	}
	edited := swFiles(w)[pinFile] + "\n"
	if err := w.Ports().Writer.Replace(upRepo, pinFile, []byte(edited)); err != nil {
		t.Fatal(err)
	}
	for _, run := range []string{"run-2", "run-3"} { // the second finds the run open still
		got, err := coreapi.JournalRecover(t.Context(), w.Ports(), upRepo, coreapi.RecoverAsk{Run: run})
		if err != nil || got.Word != model.Failed || !strings.Contains(got.Observed+got.Why, pinFile) {
			t.Errorf("the recovery over a person's edit ended %+v, %v; want failed over %s", got, err, pinFile)
		}
	}
	if now := swFiles(w)[pinFile]; now != edited {
		t.Errorf("the recovery overwrote the edit with\n%s", now)
	}
}

// withTheQueries is the contract's schemas and the queries the agent index
// reads.
func withTheQueries(t *testing.T) map[string]string {
	t.Helper()
	assets := realContractSchemas(t)
	shipped, err := filepath.Glob("../../host/assets/queries/*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range shipped {
		data, err := os.ReadFile(at)
		if err != nil {
			t.Fatal(err)
		}
		assets["queries/"+filepath.Base(at)] = string(data)
	}
	return assets
}

// swOneSkip is the pin at version with the skip of rule over the whole project
// and part as its one part.
func swOneSkip(version, part, rule string) string {
	return strings.Replace(skippedPin(version, `{"rule": "`+rule+`", "reason": "kept for this project"}`), "part:base", "part:"+part, 1)
}

// TestASwitchLeavesASkipNothingArrivesAtToCheck: a skip of a rule the target
// does not hold is in the plan as orphaned, stays in the pin, and is a finding
// of the check of the switched project.
//
// Risk: a waiver of the rulebook left is lost, or stands with nobody told.
func TestASwitchLeavesASkipNothingArrivesAtToCheck(t *testing.T) {
	t.Parallel()
	const gone = "std.errors.3"
	s := swProject{files: map[string]string{"internal/legacy/a.txt": "x\n"}, target: func(files map[string]string) {
		files[format.RulebookFile] = strings.ReplaceAll(files[format.RulebookFile], `"id": "`+gone+`"`, `"id": "std.errors.30"`)
	}}
	w := s.world(t)
	ch := s.change(t, w)
	shown, _ := ch.Preview(t.Context())
	if got := sectionOf(shown.Plan, project.SwitchRekeyed); !strings.Contains(got, "skip of "+gone) || !strings.Contains(got, "orphaned") {
		t.Errorf("the plan does not list the skip as orphaned:\n%s", got)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	ask := upProject{}.asked(w)
	ask.Today = today
	got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo, pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	if f := ofKind(got, model.GateOrphanedWaiver); len(f) != 1 || f[0].Entity != "skip of "+gone {
		t.Errorf("the check's orphaned waivers are %+v, want the skip of %s", f, gone)
	}
}

// TestASwitchMovesAPinBumpedPastItsLock: a pin that names a release its lock
// does not hold is moved from the lock's release, the one the project was
// judged at, and the plan names the version the pin's file has.
//
// Risk: the plan shows a version the file does not hold, or the lock says the
// project came from a release it never read.
func TestASwitchMovesAPinBumpedPastItsLock(t *testing.T) {
	t.Parallel()
	skips := []string{skipLine("std.errors.2", "internal/legacy"), skipLine("std.errors.3", "internal/legacy")}
	s := swProject{files: map[string]string{pinFile: skippedPin("1.1.0", skips...)}}
	w := s.world(t)
	ch := s.change(t, w)
	shown, _ := ch.Preview(t.Context())
	var before []string
	for _, c := range shown.Plan.Delta.Changes {
		before = append(before, c.Before)
	}
	if !slices.Contains(before, "1.1.0") {
		t.Errorf("the plan's changes are from %q, want the pin's own 1.1.0", before)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	if got, want := swFiles(w)[upLock], swLock(t, s, "fixture-parent"); got != want {
		t.Errorf("the lock is\n%s\nwant\n%s", got, want)
	}
}

// TestASwitchSaysItsOwnWord: what stops a switch as it reads its target's source
// says to run gragas switch again, and nowhere to run an upgrade.
func TestASwitchSaysItsOwnWord(t *testing.T) {
	t.Parallel()
	broken := errors.New("the host did not answer")
	for name, c := range map[string]struct {
		s      swProject
		medium func(port.Medium) port.Medium
		says   string
	}{
		"a form not fetched from": {medium: func(m port.Medium) port.Medium {
			return unlistedVersions{m, fmt.Errorf("%w: none", port.ErrSourceForm)}
		}, says: "correct the switch's source, "},
		"versions not listed": {medium: func(m port.Medium) port.Medium { return unlistedVersions{m, broken} }},
		"a list not read":     {medium: func(m port.Medium) port.Medium { return unreadListMedium{m, broken} }},
		"a newer list":        {s: swProject{withdrawn: "format: 2\nwithdrawn: []\n"}},
		"a part it lacks": {s: swProject{target: func(files map[string]string) {
			files[format.RulebookFile] = strings.ReplaceAll(files[format.RulebookFile], `"slug": "base"}`, `"slug": "other"}`)
		}}},
	} {
		w := c.s.world(t)
		p := w.Ports()
		if c.medium != nil {
			p.Medium = c.medium(p.Medium)
		}
		_, r, err := c.s.over(t, p, w)
		if err != nil || r == nil {
			t.Errorf("%s: got %s, %v; want a stop", name, said(r), err)
			continue
		}
		all := r.Observed() + "\n" + strings.Join(r.Steps(), "\n")
		if !strings.Contains(all, c.says+"and run gragas switch again") || strings.Contains(all, "upgrade") {
			t.Errorf("%s: the switch says\n%s", name, all)
		}
	}
}

// TestASwitchSaysNoListedName: the plan's sections as a screen shows them, the
// two releases its closing lines name and a refusal hold <name> where a listed
// name stood, and with no list the words stand.
//
// Risk: a rulebook's or a source's word reaches the screen.
func TestASwitchSaysNoListedName(t *testing.T) {
	t.Parallel()
	const listed = "fixture-parent"
	saidBy := func(names string) string {
		t.Helper()
		s := swProject{}
		if names != "" {
			s.ask = func(a *coreapi.SwitchAsk) { a.Project.NamesFile = "/names" }
		}
		w := s.world(t)
		w.SeedOutside("/names", names+"\n")
		ch := s.change(t, w)
		shown, _ := ch.Preview(t.Context())
		out := []string{ch.Moved().From, ch.Moved().To}
		for _, title := range []string{project.SwitchMap, project.SwitchWritten, project.SwitchRekeyed} {
			out = append(out, sectionOf(shown.Plan, title))
		}
		return strings.Join(out, "\n")
	}
	for _, list := range []string{listed, "^" + listed + "$"} {
		if got := saidBy(list); strings.Contains(got, listed) || !strings.Contains(got, "<name>") {
			t.Errorf("under the list %s the switch says a listed name:\n%s", list, got)
		}
	}
	if got := saidBy(""); !strings.Contains(got, listed) || strings.Contains(got, "<name>") {
		t.Errorf("with no list the switch says\n%s", got)
	}
	s := swProject{withdrawn: "format: 1\nwithdrawn:\n  - release: 2.0.0\n    reason: held by zorbquux\n    date: 2026-11-20\n",
		ask: func(a *coreapi.SwitchAsk) { a.Project.NamesFile = "/names" }}
	w := s.world(t)
	w.SeedOutside("/names", "zorbquux\n")
	if _, r, err := s.over(t, w.Ports(), w); err != nil || r == nil || strings.Contains(said(r), "held by") || !strings.Contains(said(r), model.HeldText) {
		t.Errorf("a withdrawn target is said as %s, %v", said(r), err)
	}
	// a pin marked private is told the reason, the listed name still hidden
	s.files = map[string]string{pinFile: strings.Replace(skippedPin("1.0.0"), "{", `{"private": true,`, 1)}
	w = s.world(t)
	w.SeedOutside("/names", "zorbquux\n")
	if _, r, err := s.over(t, w.Ports(), w); err != nil || r == nil || strings.Contains(said(r), "zorbquux") || !strings.Contains(said(r), "held by <name>") {
		t.Errorf("a withdrawn target of a private pin is said as %s, %v", said(r), err)
	}
	s = swProject{ask: func(a *coreapi.SwitchAsk) { a.Rulebook, a.Project.NamesFile = listed, "/names" }}
	w = s.world(t)
	w.SeedOutside("/names", "status\n")
	if _, r, err := s.over(t, w.Ports(), w); err != nil || r == nil || !slices.Contains(r.Steps(), "gragas switch --help") {
		t.Errorf("a stop whose line to type holds a listed word is said as %s, %v; want gragas switch --help", said(r), err)
	}
}

// TestASwitchRunsNoTool: a switch to a release of the version the project is
// locked at compares no line by what a tool prints, as an upgrade that moves
// the release does not.
//
// Risk: a tool of the target runs before a person said yes.
func TestASwitchRunsNoTool(t *testing.T) {
	t.Parallel()
	asked := 0
	s := swProject{holds: "1.0.0", files: map[string]string{ownAt: ownThree}, target: func(files map[string]string) {
		shipsPlugin(t, files, "standin", places, mergesOwn()...)
		files["presets/standin/standin.conf"] = placedText
	}}
	s.plant = func(w *porttest.World) {
		p := printedBound(w, rootOf(t, w))
		compare := p.OnCompare
		p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
			asked++
			return compare(in)
		}
		installsStandin(w)
		approvesShipped(w, s.arrived(t))
	}
	w := s.world(t)
	s.ask = func(a *coreapi.SwitchAsk) { runsTools(w, &a.Project) }
	ch := s.change(t, w)
	shown, _ := ch.Preview(t.Context())
	if got := sectionOf(shown.Plan, "After the packages are installed"); asked != 0 || !strings.Contains(got, "it runs standin") {
		t.Errorf("the switch compared %d times and says\n%s", asked, got)
	}
}

// TestASwitchWritesTheAgentFilesFromTheSkipsItLeaves: in a project opted in to
// a harness, the agent files are built from what a check of the switched
// project judges: a rule skipped under its new id is left out of both.
//
// Risk: the switch writes agent files that still name the rule, and the next
// check calls them stale.
func TestASwitchWritesTheAgentFilesFromTheSkipsItLeaves(t *testing.T) {
	t.Parallel()
	s := swProject{ships: func(files map[string]string) {
		files["plugins/fixture/1.0.0/plugin.json"], files["plugins/fixture/1.0.0/plugin.wasm"] = string(harnessManifest("fixture", "1.0.0")), string(listWasm())
		files[format.RulebookFile] = strings.ReplaceAll(files[format.RulebookFile], `"slug": "base"}`, `"slug": "std"}`)
	}}
	left := s.left(t)
	s.files = map[string]string{pinFile: swOneSkip("1.0.0", "std", "std.errors.2"), upLock: upLockOf("1.0.0", porttest.TreeSum(left), left), "go.mod": "module demo\n\ngo 1.26\n"}
	optedInto(t)(s.files)
	s.ask = func(a *coreapi.SwitchAsk) { a.Project.Files.Manifest = ".gragas/manifest.json" }
	s.plant = func(w *porttest.World) {
		approvesShipped(w, s.arrived(t))
		seedsBookQueries(w)
		w.SeedAssets(withTheQueries(t))
	}
	w := s.world(t)
	w.SeedRepo(rootOf(t, w), porttest.Repo{Heads: map[string]porttest.Rev{"HEAD": {Files: s.files}}})
	if out := s.change(t, w).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the switch ended %+v (%s), want done", out, said(out.Refusal))
	}
	written := answersLoaded(t, w)
	if pin := swFiles(w)[pinFile]; !strings.Contains(pin, `"new": "std.errors.20"`) {
		t.Fatalf("the skip was not paired:\n%s", pin)
	}
	book := []model.StoreFile{{Name: format.RulebookFile, Data: []byte(s.arrived(t)[format.RulebookFile])}}
	if err := coreapi.AgentsBuiltWith(t.Context(), w.Ports(), upRepo, upProject{}.asked(w), book, nil); err != nil {
		t.Fatal(err)
	}
	if judged := answersLoaded(t, w); judged != written || !strings.Contains(judged, `"rule_id":"std.errors.20","verdict":"left_out"`) {
		t.Errorf("the switch built the agent files from\n%s\nand a check of the switched project judges\n%s", written, judged)
	}
}

// TestASwitchOverASpoiledCopySaysToSwitchAgain: a plugin manifest of the target
// that changed in the releases cache, or cannot be read there, ends the switch
// with the way on, and the command to run again is the switch. Risk: a person
// told to run an upgrade of the rulebook they are leaving.
func TestASwitchOverASpoiledCopySaysToSwitchAgain(t *testing.T) {
	t.Parallel()
	s := swProject{
		ships: func(files map[string]string) {
			shipsPlugin(t, files, "golangci-lint", `"delivery": "none", "extends": false, "wiring": {"install": ["npm", "install", "--save-dev", "a@1.0.0"]}`)
		},
		target: func(files map[string]string) {
			shipsPlugin(t, files, "golangci-lint", `"delivery": "none", "extends": false, "wiring": {"install": ["npm", "install", "--save-dev", "a@1.1.0"]}`)
		},
	}
	for name, c := range map[string]struct {
		spoiled spoiledManifest
		word    model.Word
		hint    string
	}{
		"changed": {spoiledManifest{data: []byte("{}")}, model.Refused, "change nothing in the releases cache, and run gragas switch again"},
		"unread":  {spoiledManifest{err: errors.New("no leave to read")}, model.NotReady, "make the releases cache readable and run gragas switch again"},
	} {
		w := s.world(t)
		before := swFiles(w)
		p := w.Ports()
		c.spoiled.Tree = p.Tree
		p.Tree = c.spoiled
		_, r, err := s.over(t, p, w)
		if err != nil || r == nil {
			t.Fatalf("%s: got %s, %v; want a refusal", name, said(r), err)
		}
		if r.Word() != c.word || r.Hint() != c.hint || !strings.Contains(r.Observed(), "the plugin manifests of release 2.0.0 of globex") {
			t.Errorf("%s: ends %s %q with %q, want %s with %q", name, r.Word(), r.Observed(), r.Hint(), c.word, c.hint)
		}
		if after := swFiles(w); !maps.Equal(after, before) {
			t.Errorf("%s: the switch wrote %+v", name, after)
		}
	}
}

// TestASwitchOfAPinOfOneStopsOnTheLevelLineOfItsRulebook: a level line for the
// one rulebook the pin lists stops the switch and says what to do. Risk: the
// stop says to name another release.
func TestASwitchOfAPinOfOneStopsOnTheLevelLineOfItsRulebook(t *testing.T) {
	t.Parallel()
	s := swProject{}
	w := s.world(t)
	var pin map[string]any
	if data, _ := w.File(upRepo, pinFile); json.Unmarshal([]byte(data), &pin) != nil {
		t.Fatalf("the pin is %q", data)
	}
	const name = "fixture-parent"
	pin["level"] = []map[string]any{{"for": "book:" + name, "is": "report"}}
	data, err := json.Marshal(pin)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Ports().Writer.Replace(upRepo, pinFile, append(data, '\n')); err != nil {
		t.Fatal(err)
	}
	_, r, err := s.over(t, w.Ports(), w)
	want := ".gragas/pin.json line 1: the level is for book:" + name + ", and the switch leaves that rulebook"
	if err != nil || !strings.Contains(said(r), want) || !strings.Contains(said(r), "write it for book:globex") {
		t.Errorf("refusal %q (%v), want %q", said(r), err, want)
	}
}
