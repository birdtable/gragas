package coreapi_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// pairedID is the rule both rulebooks of pairedSeveral write and word
// otherwise, and pairedLater the id a join gives the later one's.
const (
	pairedID    = "std.errors.2"
	pairedLater = "second:" + pairedID
)

// paired is book with pairedID bound to lint-b and listing one pair.
func paired(book model.Book) model.Book {
	book.Rules = slices.Clone(book.Rules)
	r := &book.Rules[1]
	r.Pairs = []model.Pair{{Number: 1, Target: model.TargetSource}}
	r.Bindings = []model.Binding{{Tool: "lint-b", Target: model.TargetSource, Key: "wrap-errors", Value: true, Severity: model.SeverityError, Pair: 1, PairPath: "errors.go", Rung: 1}}
	return book
}

// pairedTree is the release version of rulebook i, whose pair of pairedID is
// its own.
func pairedTree(t *testing.T, i int, book model.Book, more func(map[string]string)) map[string]string {
	t.Helper()
	tree, _ := parentRelease(bookText(t, paired(book)))
	word := []string{"first", "second"}[i]
	tree["pairs/"+pairedID+"/1/good.go"] = "package x // " + word + " good\n"
	tree["pairs/"+pairedID+"/1/bad.go"] = "package x // " + word + " bad\n"
	if more != nil {
		more(tree)
	}
	return tree
}

// pairedSeveral is a project of two rulebooks which each have their own pair of
// pairedID.
func pairedSeveral(t *testing.T, more func(map[string]string)) severalProject {
	t.Helper()
	return setUpSeveralAt(t, "/repo", func(i int, _ map[string]string) map[string]string {
		return pairedTree(t, i, []func(*testing.T) model.Book{followedBook, secondBook}[i](t), more)
	})
}

// exampled are change lines that give each of rules the project's examples, and
// the examples themselves.
func exampled(rules ...string) ([]map[string]any, map[string]string) {
	var lines []map[string]any
	for _, r := range rules {
		lines = append(lines, map[string]any{"rule": r, "examples": map[string]string{"good": "ex/good.go", "bad": "ex/bad.go"}, "reason": "ours"})
	}
	return lines, map[string]string{"ex/good.go": "package x // our good\n", "ex/bad.go": "package x // our bad\n", "lint.json": "{}\n"}
}

// laidSandbox keeps the bytes of every file laid out for a run.
type laidSandbox struct {
	port.Sandbox
	laid *strings.Builder
}

func (s laidSandbox) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	for _, f := range p.Fixtures {
		s.laid.Write(f.Data)
	}
	return s.Sandbox.Prepare(ctx, p)
}

// verified is verify over the pairs of s, and all that was laid out for its
// runs.
func (s severalProject) verified(t *testing.T) (model.Verify, string) {
	t.Helper()
	pl := servedBy(s.w, s.root, "b-lint", "1.0.0", "lint-b")
	pl.Facts.ResolveFrom, pl.Facts.CodeConfigs, pl.Facts.ConfigLoadsCode = nil, []string{}, new(false)
	pl.Facts.Config = &plugin.ToolConfig{Files: []string{"lint.json"}}
	pl.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-b", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	plan := pl.OnPlan
	pl.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
		if in.For != plugin.ForRun {
			return plan(in)
		}
		return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: "lint-b", Argv: in.Fixtures}}}}, nil
	}
	s.w.SeedTool("lint-b", model.Found{Path: "/tools/lint-b", Version: "1.5.0"})
	s.w.SeedStep("lint-b", plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
	p := s.w.Ports()
	laid := &strings.Builder{}
	p.Steps = &pairSteps{Steps: p.Steps, bad: "errors.go:1:wrap-errors:wrap the error\n"}
	p.Sandbox = laidSandbox{Sandbox: p.Sandbox, laid: laid}
	a := severalAsk(s.w)
	a.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Root: s.root}
	a.OpenHistory = func() (port.History, error) { return p.History, nil }
	got, err := coreapi.VerifyProject(t.Context(), p, string(s.root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	return got, laid.String()
}

// answerOf is verify's answer for rule.
func answerOf(got model.Verify, rule model.RuleID) string {
	i := slices.IndexFunc(got.Rules, func(r model.VerifyRule) bool { return r.Rule == rule })
	if i < 0 {
		return "none"
	}
	return got.Rules[i].Answer + " " + got.Rules[i].Why
}

// TestVerifyOfSeveralRunsThePairOfALaterRulebooksRule: each rulebook's rule is
// proved on its own release's pair, or on the project's examples where a line
// gives them. Risk: a later rulebook's pair is sought in the first release,
// under the id the join writes.
func TestVerifyOfSeveralRunsThePairOfALaterRulebooksRule(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		lines       []string
		laid, never []string
	}{
		"the releases' pairs":    {laid: []string{"first bad", "second bad"}, never: []string{"our bad"}},
		"the project's examples": {lines: []string{pairedLater}, laid: []string{"first bad", "our bad"}, never: []string{"second bad"}},
	} {
		s := pairedSeveral(t, nil)
		lines, files := exampled(c.lines...)
		member := ""
		if len(lines) > 0 {
			member = "change"
		}
		s.holds(t, member, lines, files)
		got, laid := s.verified(t)
		if a := answerOf(got, pairedLater); a != model.VerifyHolds+" " {
			t.Errorf("%s: %s is %q; want it to hold (%+v)", name, pairedLater, a, got.Rules)
		}
		for _, want := range c.laid {
			if !strings.Contains(laid, want) {
				t.Errorf("%s: no run was laid the pair with %q: %q", name, want, laid)
			}
		}
		for _, no := range c.never {
			if strings.Contains(laid, no) {
				t.Errorf("%s: a run was laid the pair with %q: %q", name, no, laid)
			}
		}
	}
}

// TestAClaimOfSeveralRunsOnALaterRulebooksPair: a claim with a command of a
// later rulebook's rule is run on that release's pair. Risk: it is answered
// that the rule has no pair.
func TestAClaimOfSeveralRunsOnALaterRulebooksPair(t *testing.T) {
	t.Parallel()
	s := pairedSeveral(t, nil)
	s.holds(t, "change", []map[string]any{{
		"rule": pairedLater, "by": map[string]string{"tool": "ktlint", "rule": "no-x"},
		"files": []string{"lint.yml"}, "try": []string{"ktlint", "{file}"}, "reason": "ours",
	}}, map[string]string{"lint.yml": "x: 1\n", "lint.json": "{}\n"})
	s.w.SeedClaimProgram("ktlint", "/tools/ktlint")
	var placed []string
	s.w.OnClaimCommand(func(model.TryCommand) (model.Output, error) {
		fixtures := s.w.Prepared[len(s.w.Prepared)-1].Fixtures
		placed = append(placed, string(fixtures[len(fixtures)-1].Data))
		if strings.Contains(placed[len(placed)-1], " bad") {
			return model.Output{Code: 1, Stdout: []byte("bad.go:1: (no-x)\n")}, nil
		}
		return model.Output{}, nil
	})
	p := s.w.Ports()
	a := severalAsk(s.w)
	a.OpenHistory = func() (port.History, error) { return p.History, nil }
	shown, err := coreapi.ShowClaimCommands(t.Context(), p, string(s.root), ".gragas/pin.json", a)
	if err != nil || len(shown) != 1 {
		t.Fatalf("shown %+v, %v", shown, err)
	}
	if _, err := coreapi.ApproveClaimCommand(t.Context(), p, string(s.root), ".gragas/pin.json", a, shown[0].Digest); err != nil {
		t.Fatal(err)
	}
	got, _ := s.verified(t)
	if len(got.Claims) != 1 || got.Claims[0].Answer != model.ClaimProven {
		t.Errorf("the claim is answered %+v", got.Claims)
	}
	if !slices.ContainsFunc(placed, func(d string) bool { return strings.Contains(d, "second bad") }) {
		t.Errorf("the command ran over %q; want the second release's pair", placed)
	}
}

// TestCheckOfSeveralHoldsALaterRulebooksExamplesToItsPair: a line of examples
// for a later rulebook's rule replaces that release's pair, and one that cannot
// stand is a finding under the joined id. Risk: check finds no pair to replace
// and faults a right line.
func TestCheckOfSeveralHoldsALaterRulebooksExamplesToItsPair(t *testing.T) {
	t.Parallel()
	for name, gone := range map[string]bool{"the examples stand": false, "an example is not there": true} {
		s := pairedSeveral(t, nil)
		lines, files := exampled(pairedLater)
		if gone {
			delete(files, "ex/bad.go")
		}
		s.holds(t, "change", lines, files)
		a := severalAsk(s.w)
		a.OpenHistory = func() (port.History, error) { return s.w.Ports().History, nil }
		got, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", a)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		found := ofKind(got, model.GateExemption)
		if !gone && len(found) != 0 || gone && (len(found) != 1 || !strings.Contains(found[0].Entity, pairedLater)) {
			t.Errorf("%s: check finds %+v", name, found)
		}
	}
}

// TestExplainOfSeveralShowsTheProjectsExamplesOfALaterRulebooksRule: explain
// shows them, naming the release's files as that release has them.
func TestExplainOfSeveralShowsTheProjectsExamplesOfALaterRulebooksRule(t *testing.T) {
	t.Parallel()
	s := pairedSeveral(t, nil)
	lines, files := exampled(pairedLater)
	s.holds(t, "change", lines, files)
	p := s.w.Ports()
	a := severalAsk(s.w)
	a.OpenHistory = func() (port.History, error) { return p.History, nil }
	got, err := coreapi.ExplainProject(t.Context(), p, string(s.root), ".gragas/pin.json", []string{pairedLater}, a)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	if got.Says == nil || got.Says.Pair == nil || got.Says.Rulebook == nil || got.Says.Rulebook.Examples == nil {
		t.Fatalf("says %+v", got.Says)
	}
	if !strings.Contains(got.Says.Pair.Bad.Text, "our bad") {
		t.Errorf("explain shows %q", got.Says.Pair.Bad.Text)
	}
	if at := got.Says.Rulebook.Examples.Bad; at != "pairs/"+pairedID+"/1/bad.go" {
		t.Errorf("the release's file is named %q", at)
	}
}

// reviewerManifest is a harness that has one review file, which shows pairs.
func reviewerManifest() []byte {
	return []byte(`{"contract": 4, "needs": [], "kind": "harness", "name": "fixture", "version": "1.0.0", ` +
		`"harness": {"folder": ".harness/rules", "index": "INDEX.md"}, "wasm": "` + string(digest.Prefixed(listWasm())) + `"}` + "\n")
}

// reviewsBoth answers the review file's query with pairedID and the later
// rulebook's, and all else as agentTables does.
type reviewsBoth struct{ port.Store }

func (s reviewsBoth) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	book, err := s.Store.Load(ctx, tables, checks, definitions, files)
	if err != nil {
		return nil, err
	}
	return reviewedBoth{book}, nil
}

type reviewedBoth struct{ port.Rulebook }

func (b reviewedBoth) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	if slices.Contains(savedQueries("review-rules"), query) {
		return model.StoreRows{Columns: []string{"rule_id", "question", "applies", "pair", "tool_checked"}, Rows: [][]any{
			{pairedLater, "Is it wrapped?", "", int64(1), false},
			{pairedID, "Is it wrapped?", "", int64(1), false},
		}}, nil
	}
	return b.Rulebook.Select(ctx, query, params...)
}

// reviewer is the ports of s with the review rows of both rulebooks.
func (s severalProject) reviewer() port.Ports {
	p := s.served()
	p.Store = reviewsBoth{p.Store}
	return p
}

// TestTheReviewFileOfSeveralHoldsTheProjectsExamples: the opt-in, check and an
// upgrade of one rulebook render the project's examples of both rulebooks'
// rules. Risk: an upgrade reads the pairs below no root and stops, or a later
// rulebook's rule keeps its release's pair.
func TestTheReviewFileOfSeveralHoldsTheProjectsExamples(t *testing.T) {
	t.Parallel()
	ships := func(tree map[string]string) {
		tree["plugins/fixture/1.0.0/plugin.json"] = string(reviewerManifest())
		tree["plugins/fixture/1.0.0/plugin.wasm"] = string(listWasm())
	}
	s := pairedSeveral(t, ships)
	lines, files := exampled(pairedID, pairedLater)
	s.holds(t, "change", lines, files)
	sum := pluginbundle.BundleOf([]model.File{{Path: "plugin.json", Data: reviewerManifest()}, {Path: "plugin.wasm", Data: listWasm()}}).Read
	// a fake world's approval, seeded as its own, and no approve of this machine's
	if err := s.w.Ports().Trust.Approve(t.Context(), model.Approval{Digest: sum, Ref: "fixture@1.0.0", Grants: sum}); err != nil {
		t.Fatal(err)
	}
	s.optsInOn(t, s.reviewer(), "opt-in")
	held := func(when string) {
		t.Helper()
		text := mustFile(t, s.w, s.root, ".harness/rules/INDEX.md")
		if strings.Count(text, "our bad") != 2 || strings.Contains(text, "second bad") || strings.Contains(text, "first bad") {
			t.Errorf("%s the review file is:\n%s", when, text)
		}
	}
	held("after the opt-in")

	now := s.files(t)
	index := map[string]string{".gragas/pin.json": now[0], ".gragas/lock.json": now[1], "ex/good.go": "x", "ex/bad.go": "x"}
	seededRepo(s.w, s.root, index)
	a := manifested(s.w)
	a.Plugins = coreapi.AuditPlugins{Plugins: s.w.Ports().Plugins, Root: s.root}
	a.OpenHistory = func() (port.History, error) { return s.w.Ports().History, nil }
	checked, err := coreapi.CheckProjectAt(t.Context(), s.reviewer(), string(s.root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range checked.Findings {
		t.Errorf("check finds %s: %s", f.Entity, f.Msg)
	}

	book := secondBook(t)
	book.Identity.Version = "1.1.0"
	book.Rules[3].Statement += " Said again."
	s.w.SeedAnnotatedRelease(secondFrom, "v1.1.0", "second", pairedTree(t, 1, book, ships))
	s.w.Instant(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	ch, r, err := s.askOn(t, s.reviewer(), "second")
	applied(t, ch, r, err)
	held("after the upgrade")
}

// TestCheckOfSeveralTakesTheWordsOfALaterRulebooksRuleAsAnUpgradeLeftThem: an
// upgrade writes what a line with words was written over, the release's pair
// with it, and check of the same pair finds nothing. Risk: one of the two reads
// the pair of another release, and check says the rulebook moved.
func TestCheckOfSeveralTakesTheWordsOfALaterRulebooksRuleAsAnUpgradeLeftThem(t *testing.T) {
	t.Parallel()
	s := pairedSeveral(t, nil)
	lines, files := exampled(pairedLater)
	lines[0]["sentence"] = "Keep the words of this project."
	s.holds(t, "change", lines, files)
	book := secondBook(t)
	book.Identity.Version = "1.1.0"
	book.Rules[1].Statement += " Said again."
	s.w.SeedAnnotatedRelease(secondFrom, "v1.1.0", "second", pairedTree(t, 1, book, nil))
	ch, r := s.upgrade(t, "second")
	applied(t, ch, r, nil)
	// the line answered: the sentence is the new one, the pair's digest as the
	// upgrade wrote it
	var pin struct {
		Change []map[string]any `json:"change"`
	}
	if err := json.Unmarshal([]byte(s.files(t)[0]), &pin); err != nil {
		t.Fatal(err)
	}
	was, ok := pin.Change[0]["was_words"].(map[string]any)
	if !ok || was["examples"] == nil {
		t.Fatalf("the upgrade wrote no was_words of the pair: %+v", pin.Change)
	}
	was["sentence"] = book.Rules[1].Statement
	s.holds(t, "change", pin.Change, files)
	a := severalAsk(s.w)
	a.OpenHistory = func() (port.History, error) { return s.w.Ports().History, nil }
	got, err := coreapi.CheckProjectAt(t.Context(), s.w.Ports(), string(s.root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Findings {
		t.Errorf("check finds %s: %s", f.Entity, f.Msg)
	}
	for _, left := range got.Exempt {
		t.Errorf("check leaves %s", left)
	}
}

func (laidSandbox) Floor() model.Level { return model.Isolated }
