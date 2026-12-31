package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// companyRules is the base of the move tests: go.errors.1 with its setting,
// go.errors.2 and go.errors.3.
func companyRules(version string, edit ...func(*model.Book)) map[string]string {
	base := proveBookValue(append([]func(*model.Book){func(b *model.Book) {
		third := b.Rules[1]
		third.ID, third.Statement, third.Status = "go.errors.3", "Return early.", model.Active
		fifth := third
		fifth.ID, fifth.Statement = "go.errors.5", "Keep the message short."
		b.Rules = append(b.Rules, third, fifth)
	}}, edit...)...)
	base.Identity.Name, base.Identity.Version = "company", version
	out := porttest.BookFiles(base)
	out["pairs/go.errors.1/1/good.go"] = "package x\n"
	out["pairs/go.errors.1/1/bad.go"] = "package x // bad\n"
	return out
}

// smallRulebook is a rulebook on the base at 0.9.0 with a changed rule, a
// skipped rule, a level line and a rule of its own. Release 0.10.0 of the base
// is next; with none, 0.9.0 is the only one.
func smallRulebook(t *testing.T, next map[string]string) (proveWorld, coreapi.Releases) {
	t.Helper()
	old := companyRules("0.9.0")
	own := proveBookValue()
	mine := own.Rules[1]
	mine.ID, mine.Statement = "go.errors.9", "Name the error in the log."
	own.Rules = []model.Rule{mine}
	files := map[string]string{}
	for name, text := range porttest.BookFiles(own) {
		data, _ := coreapi.CanonicalLines(name, []byte(text))
		files["book/"+name] = string(data)
	}
	files["book/rulebook.json"] = strings.Replace(files["book/rulebook.json"], "{",
		`{"base":{"name":"company","version":"0.9.0","source":"`+fixtureParent+`","fingerprint":"`+porttest.TreeSum(old)+`"},`+
			`"change":[{"rule":"go.errors.1","value":false,"reason":"the wrapper does it"}],`+
			`"skip":[{"rule":"go.errors.2","reason":"we log at the edge"}],`+
			`"level":[{"for":"rule:go.errors.3","is":"error"}],`, 1)
	pw := proveWorldOver(t, "lint-a", "1.0.0", maps.Clone(files))
	pw.w.Seed(releasesCache, nil)
	pw.w.SeedRelease(fixtureParent, "v0.9.0", old)
	if next != nil {
		pw.w.SeedAnnotatedRelease(fixtureParent, "v0.10.0", "company", next)
	}
	pw.w.CommitTip(fixtureParent, "README.md", "a base\n")
	return pw, coreapi.Releases{Cache: releasesCache, Fetch: true, Contracts: pw.ports.Schema}
}

func moveOf(t *testing.T, pw proveWorld, ua coreapi.BaseUpgradeAsk) (*coreapi.Change, *model.Refusal, error) {
	t.Helper()
	ua.Root = pw.root
	return coreapi.BaseUpgrade(t.Context(), pw.ports, changeAsk(pw.root, "gragas upgrade"), ua)
}

func rulebookText(t *testing.T, pw proveWorld, name string) string {
	t.Helper()
	data, err := pw.ports.Tree.Read(pw.root, "book/"+name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func sectionText(p model.Plan) string {
	var out []string
	for _, s := range p.Sections {
		out = append(out, s.Title+":")
		out = append(out, s.Lines...)
	}
	return strings.Join(out, "\n")
}

// TestARulebookMovesItsBaseAndKeepsItsThreeDifferences: the plan says what the
// new release brings and writes nothing; the yes writes the new version and
// fingerprint and a history line, and the skip, level and change lines stay.
// Risk: a rulebook loses its own lines, or takes a release nobody saw.
func TestARulebookMovesItsBaseAndKeepsItsThreeDifferences(t *testing.T) {
	t.Parallel()
	next := companyRules("0.10.0", func(b *model.Book) {
		b.Rules[0].Statement = "Wrap every error."
		added := b.Rules[2]
		added.ID, added.Statement = "go.errors.4", "Name the error."
		b.Rules = append(b.Rules[:3], added)
	})
	pw, releases := smallRulebook(t, next)
	was := rulebookText(t, pw, "rulebook.json")
	mine := rulebookText(t, pw, "language/go/rules/errors.jsonl")
	ch, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{ContentHash: porttest.TreeSum(next), Releases: releases})
	if err != nil || refused != nil {
		t.Fatalf("BaseUpgrade: %+v, %v", refused, err)
	}
	shown, _ := ch.Preview(t.Context())
	if shown.Refusal != nil || shown.Failure != nil {
		t.Fatalf("Preview: %+v %+v", shown.Refusal, shown.Failure)
	}
	said := sectionText(shown.Plan)
	for _, want := range []string{"rule go.errors.4: added", "rule go.errors.1: its sentence changed",
		"go.errors.5: gone from 0.10.0",
		"skip go.errors.2", "level rule:go.errors.3", "change go.errors.1"} {
		if !strings.Contains(said, want) {
			t.Errorf("the plan does not say %q:\n%s", want, said)
		}
	}
	if got := rulebookText(t, pw, "rulebook.json"); got != was {
		t.Errorf("the plan wrote rulebook.json:\n%s", got)
	}
	if _, err := pw.ports.Tree.Read(pw.root, "book/history.jsonl"); err == nil {
		t.Error("the plan wrote a history line")
	}

	out := ch.Apply(t.Context(), shown.Plan.Digest)
	if out.Word != model.Done {
		t.Fatalf("Apply: %+v %+v %v", out.Refusal, out.Failure, out.Cause)
	}
	want := strings.Replace(was, `"version":"0.9.0"`, `"version":"0.10.0"`, 1)
	want = strings.Replace(want, porttest.TreeSum(companyRules("0.9.0")), porttest.TreeSum(next), 1)
	if got := rulebookText(t, pw, "rulebook.json"); got != want {
		t.Errorf("rulebook.json is\n%s\nwant\n%s", got, want)
	}
	if got := rulebookText(t, pw, "language/go/rules/errors.jsonl"); got != mine {
		t.Errorf("the rulebook's own rule is\n%s\nwant\n%s", got, mine)
	}
	if got := rulebookText(t, pw, "history.jsonl"); got != movedLine {
		t.Errorf("history.jsonl is\n%s\nwant\n%s", got, movedLine)
	}
	v, err := coreapi.ValidateReleased(t.Context(), pw.ports, pw.root, "", releases)
	if err != nil || len(v.Findings) != 0 {
		t.Errorf("validate after the move: %+v, %v", v.Findings, err)
	}
}

// movedLine is the history of the small rulebook after its move.
const movedLine = `{"after":{"status":"active"},"changed":[{"after":"sha256:11279ee50f52ad3f9b60d1e9debaa973a08dfa476fb0cddcf87868ffc6475354","before":"sha256:30c99e8b103eacbe6f6d6e1b54b06ca6d5f3164b4f50094334a517ae95ca8fba","field":"base.version"}],"command":"gragas upgrade","entity":"rulebook:example","format":3,"kind":"upgrade","number":1,"plan":"sha256:304544649dbc84f2020271e061e870948e67ed3cd5441be5d28614b6ab30c5e5","when":"2026-11-29T10:00:00Z","who":"gragas test"}` + "\n"

// TestAMoveNamesALineWhoseRuleIsGoneAndRefusesTheYes: a skip, change or level
// line on a rule the new release holds no more is named, and nothing is written.
// Risk: the move leaves a rulebook no release can be made from.
func TestAMoveNamesALineWhoseRuleIsGoneAndRefusesTheYes(t *testing.T) {
	t.Parallel()
	for line, gone := range map[string]model.RuleID{"skip go.errors.2": "go.errors.2", "change go.errors.1": "go.errors.1", "level rule:go.errors.3": "go.errors.3"} {
		t.Run(line, func(t *testing.T) {
			t.Parallel()
			next := companyRules("0.10.0", func(b *model.Book) {
				b.Rules = slices.DeleteFunc(b.Rules, func(r model.Rule) bool { return r.ID == gone })
			})
			if gone == "go.errors.1" {
				delete(next, "pairs/go.errors.1/1/good.go")
				delete(next, "pairs/go.errors.1/1/bad.go")
			}
			pw, releases := smallRulebook(t, next)
			was := rulebookText(t, pw, "rulebook.json")
			ch, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{ContentHash: porttest.TreeSum(next), Releases: releases})
			if err != nil || refused != nil {
				t.Fatalf("BaseUpgrade: %+v, %v", refused, err)
			}
			shown, _ := ch.Preview(t.Context())
			if said := sectionText(shown.Plan); !strings.Contains(said, line+" (line 1): release 0.10.0 of the base holds no such rule") {
				t.Errorf("the plan does not name the line:\n%s", said)
			}
			if why, _, _ := ch.Unanswered(); why == "" {
				t.Error("the plan says a yes can apply it")
			}
			if out := ch.Apply(t.Context(), shown.Plan.Digest); out.Word != model.Refused {
				t.Errorf("Apply ended %q, want refused", out.Word)
			}
			if got := rulebookText(t, pw, "rulebook.json"); got != was {
				t.Errorf("a refused move wrote rulebook.json:\n%s", got)
			}
		})
	}
}

// TestAMoveNamesAnOwnRuleTheNewBaseHasAndRefusesTheYes: the new release has a
// rule under the id of one of the rulebook's own.
// Risk: the yes leaves a rulebook that neither validates nor releases.
func TestAMoveNamesAnOwnRuleTheNewBaseHasAndRefusesTheYes(t *testing.T) {
	t.Parallel()
	next := companyRules("0.10.0", func(b *model.Book) {
		clash := b.Rules[1]
		clash.ID = "go.errors.9"
		b.Rules = append(b.Rules, clash)
	})
	pw, releases := smallRulebook(t, next)
	was := rulebookText(t, pw, "rulebook.json")
	ch, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{ContentHash: porttest.TreeSum(next), Releases: releases})
	if err != nil || refused != nil {
		t.Fatalf("BaseUpgrade: %+v, %v", refused, err)
	}
	shown, _ := ch.Preview(t.Context())
	if said := sectionText(shown.Plan); !strings.Contains(said, "own rule go.errors.9: release 0.10.0 of the base has a rule under that id") {
		t.Errorf("the plan does not name the own rule:\n%s", said)
	}
	if out := ch.Apply(t.Context(), shown.Plan.Digest); out.Word != model.Refused {
		t.Errorf("Apply ended %q, want refused", out.Word)
	}
	if got := rulebookText(t, pw, "rulebook.json"); got != was {
		t.Errorf("a refused move wrote rulebook.json:\n%s", got)
	}
}

// TestAMoveSaysWhatTheNewBaseLocksOrAsksOfALineAndRefusesTheYes: the new
// release locks rules the rulebook skips, changes and makes louder, and asks
// for a field on each line.
// Risk: the yes leaves a rulebook that fails check and can't be released.
func TestAMoveSaysWhatTheNewBaseLocksOrAsksOfALineAndRefusesTheYes(t *testing.T) {
	t.Parallel()
	next := companyRules("0.10.0", func(b *model.Book) {
		b.Rules[1].Status = model.Active
		b.Identity.Require = []string{"owner"}
	})
	next["rulebook.json"] = strings.Replace(next["rulebook.json"], "{",
		`{"lock":["go.errors.1","go.errors.2","go.errors.3"],`, 1)
	pw, releases := smallRulebook(t, next)
	was := rulebookText(t, pw, "rulebook.json")
	ch, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{ContentHash: porttest.TreeSum(next), Releases: releases})
	if err != nil || refused != nil {
		t.Fatalf("BaseUpgrade: %+v, %v", refused, err)
	}
	shown, _ := ch.Preview(t.Context())
	said := sectionText(shown.Plan)
	for _, want := range []string{
		"go.errors.1 is locked by the rulebook company",
		"go.errors.2 is locked by the rulebook company",
		"skip of go.errors.2 holds no owner",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("the plan does not say %q:\n%s", want, said)
		}
	}
	// a louder level goes round no lock
	if strings.Contains(said, "go.errors.3 is locked") {
		t.Errorf("the plan holds a stricter line against the lock:\n%s", said)
	}
	if out := ch.Apply(t.Context(), shown.Plan.Digest); out.Word != model.Refused {
		t.Errorf("Apply ended %q, want refused", out.Word)
	}
	if got := rulebookText(t, pw, "rulebook.json"); got != was {
		t.Errorf("a refused move wrote rulebook.json:\n%s", got)
	}
}

// TestAMoveSaysToChangeALineAsItsFindingSays: a line that only lacks a field
// is mended, not taken out.
// Risk: a person drops a line the rulebook means to keep.
func TestAMoveSaysToChangeALineAsItsFindingSays(t *testing.T) {
	t.Parallel()
	next := companyRules("0.10.0", func(b *model.Book) { b.Identity.Require = []string{"owner"} })
	pw, releases := smallRulebook(t, next)
	ch, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{ContentHash: porttest.TreeSum(next), Releases: releases})
	if err != nil || refused != nil {
		t.Fatalf("BaseUpgrade: %+v, %v", refused, err)
	}
	ch.Preview(t.Context())
	_, way, _ := ch.Unanswered()
	want := "change each line as it is said there, or take it out of book/rulebook.json, then run gragas upgrade again"
	if !strings.Contains(fmt.Sprintf("%+v", way), want) {
		t.Errorf("the way on is %+v, want %q", way, want)
	}
}

// lockedNext is a release of the base that locks go.errors.1, whose value the
// rulebook changes, so that the plugin is asked to rank it.
func lockedNext(edit ...func(*model.Book)) map[string]string {
	next := companyRules("0.10.0", edit...)
	next["rulebook.json"] = strings.Replace(next["rulebook.json"], "{", `{"lock":["go.errors.1"],`, 1)
	return next
}

// closeFails are plugins that answer and then can't be closed, so the lines
// can't be held to a lock.
type closeFails struct{ port.Plugins }

func (c closeFails) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	pl, err := c.Plugins.Open(ctx, root, ref)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return unclosed{pl}, nil
}

type unclosed struct{ port.Plugin }

func (u unclosed) Close() error {
	return errors.Join(u.Plugin.Close(), errors.New("it hangs on"))
}

// TestAMoveThatCannotJudgeTheLocksSaysToMendAndRunAgain: the way on is not
// validate, which judges the release held now.
func TestAMoveThatCannotJudgeTheLocksSaysToMendAndRunAgain(t *testing.T) {
	t.Parallel()
	for look, command := range map[bool]string{false: "gragas upgrade", true: "gragas plan"} {
		next := lockedNext()
		pw, releases := smallRulebook(t, next)
		pw.ports.Plugins = closeFails{pw.ports.Plugins}
		_, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{ContentHash: porttest.TreeSum(next), Releases: releases, Look: look})
		if err != nil || refused == nil {
			t.Fatalf("BaseUpgrade: %+v, %v", refused, err)
		}
		if want := "mend what the error names, then run " + command + " again"; refused.Hint() != want || !refused.Advice() {
			t.Errorf("the way on is %q, want the advice %q", refused.Hint(), want)
		}
	}
}

// TestAMoveSaysTheLocksWereNotJudged: another line stops the move and the
// locks could not be judged.
// Risk: a person mends the one line and meets the locks as a second surprise.
func TestAMoveSaysTheLocksWereNotJudged(t *testing.T) {
	t.Parallel()
	next := lockedNext(func(b *model.Book) {
		clash := b.Rules[1]
		clash.ID = "go.errors.9"
		b.Rules = append(b.Rules, clash)
	})
	pw, releases := smallRulebook(t, next)
	pw.ports.Plugins = closeFails{pw.ports.Plugins}
	ch, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{ContentHash: porttest.TreeSum(next), Releases: releases})
	if err != nil || refused != nil {
		t.Fatalf("BaseUpgrade: %+v, %v", refused, err)
	}
	shown, _ := ch.Preview(t.Context())
	said := sectionText(shown.Plan)
	for _, want := range []string{"the locks and required fields of release 0.10.0 of the base were not judged: ", "it hangs on", "the next run judges them"} {
		if !strings.Contains(said, want) {
			t.Errorf("the plan does not say %q:\n%s", want, said)
		}
	}
}

// TestAReleaseThatCannotBeReadIsNotAFingerprintToWrite: a release the source
// does not hold.
// Risk: a person is sent to write a fingerprint that is not what is wrong.
func TestAReleaseThatCannotBeReadIsNotAFingerprintToWrite(t *testing.T) {
	t.Parallel()
	next := companyRules("0.10.0")
	pw, releases := smallRulebook(t, next)
	_, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{Version: "0.11.0", ContentHash: porttest.TreeSum(next), Releases: releases})
	if err != nil || refused == nil {
		t.Fatalf("got %+v, %v; want a refusal", refused, err)
	}
	if way := strings.Join(refused.Steps(), " "); strings.Contains(way, "fingerprint") {
		t.Errorf("the way out is %q", way)
	}
}

// TestAMoveNamesANeedlessLineAndLeavesIt: a change line whose value the new
// base has is named as needless and stays.
// Risk: a person never learns a line says nothing, or gragas deletes it.
func TestAMoveNamesANeedlessLineAndLeavesIt(t *testing.T) {
	t.Parallel()
	next := companyRules("0.10.0", boundAs(func(x *model.Binding) { x.Value = false }))
	pw, releases := smallRulebook(t, next)
	ch, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{ContentHash: porttest.TreeSum(next), Releases: releases})
	if err != nil || refused != nil {
		t.Fatalf("BaseUpgrade: %+v, %v", refused, err)
	}
	shown, _ := ch.Preview(t.Context())
	if said := sectionText(shown.Plan); !strings.Contains(said, "change go.errors.1 (line 1): needless") {
		t.Errorf("the plan does not name the needless line:\n%s", said)
	}
	if out := ch.Apply(t.Context(), shown.Plan.Digest); out.Word != model.Done {
		t.Fatalf("Apply: %+v %+v", out.Refusal, out.Failure)
	}
	if got := rulebookText(t, pw, "rulebook.json"); !strings.Contains(got, `"change":[{"rule":"go.errors.1"`) {
		t.Errorf("the needless line is gone:\n%s", got)
	}
}

// TestARulebookAtTheNewestReleaseHasNothingToUpgrade: with no newer release
// and none withdrawn, the move ends done.
// Risk: a rulebook that is current reads as one that failed.
func TestARulebookAtTheNewestReleaseHasNothingToUpgrade(t *testing.T) {
	t.Parallel()
	pw, releases := smallRulebook(t, nil)
	_, _, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{Releases: releases})
	if !errors.Is(err, coreapi.ErrNothingToUpgrade) || strings.Contains(err.Error(), "is withdrawn") {
		t.Fatalf("got %v, want nothing to upgrade", err)
	}
}

// TestAMoveRefusesAWrongOrMissingFingerprintAndWritesNothing.
// Risk: a release nobody vouched for becomes the base.
func TestAMoveRefusesAWrongOrMissingFingerprintAndWritesNothing(t *testing.T) {
	t.Parallel()
	next := companyRules("0.10.0", func(b *model.Book) { b.Rules[0].Statement = "Wrap every error." })
	for name, hash := range map[string]string{"wrong": porttest.TreeSum(companyRules("0.9.0")), "missing": ""} {
		pw, releases := smallRulebook(t, next)
		was := rulebookText(t, pw, "rulebook.json")
		ch, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{ContentHash: hash, Releases: releases})
		if err != nil || ch != nil || refused == nil || refused.Word() != model.Refused {
			t.Fatalf("%s: got %v, %+v, %v, want refused", name, ch, refused, err)
		}
		if name == "wrong" && !strings.Contains(refused.Observed(), "hash-mismatch") {
			t.Errorf("the refusal does not say the fingerprint is wrong: %s", refused.Observed())
		}
		if name == "missing" && !strings.Contains(refused.Observed(), porttest.TreeSum(next)) {
			t.Errorf("the refusal does not say the release's fingerprint: %s", refused.Observed())
		}
		if got := rulebookText(t, pw, "rulebook.json"); got != was {
			t.Errorf("%s: rulebook.json changed", name)
		}
	}
}

// TestAMoveSaysAWithdrawnReleaseAndNothingNewerEndsDone: a withdrawn release
// is not chosen, one given is said before the yes, and with nothing newer the
// move ends done.
// Risk: a rulebook moves to a release its maker took back, unsaid.
func TestAMoveSaysAWithdrawnReleaseAndNothingNewerEndsDone(t *testing.T) {
	t.Parallel()
	next := companyRules("0.10.0")
	pw, releases := smallRulebook(t, next)
	pw.w.CommitTip(fixtureParent, "withdrawn.json", jsonLine("format: 1\nwithdrawn:\n  - release: 0.10.0\n    reason: it was wrong\n    date: 2026-12-01\n"))
	_, _, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{Releases: releases})
	if err == nil || !strings.Contains(err.Error(), "nothing to upgrade") {
		t.Fatalf("got %v, want nothing to upgrade", err)
	}
	ch, refused, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{Version: "0.10.0", ContentHash: porttest.TreeSum(next), Releases: releases})
	if err != nil || refused != nil {
		t.Fatalf("BaseUpgrade: %+v, %v", refused, err)
	}
	shown, _ := ch.Preview(t.Context())
	if said := sectionText(shown.Plan); !strings.Contains(said, "release 0.10.0 is withdrawn") {
		t.Errorf("the plan does not say the withdrawal:\n%s", said)
	}
}

// TestARulebookWithNoBaseHasNothingToUpgrade: it says so and ends done.
// Risk: the run fails in a rulebook that stands on nothing.
func TestARulebookWithNoBaseHasNothingToUpgrade(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for name, text := range porttest.BookFiles(proveBookValue()) {
		files["book/"+name] = text
	}
	pw := proveWorldOver(t, "lint-a", "1.0.0", files)
	_, _, err := moveOf(t, pw, coreapi.BaseUpgradeAsk{})
	if err == nil || !strings.Contains(err.Error(), "names no base") {
		t.Fatalf("got %v, want that the rulebook names no base", err)
	}
}
