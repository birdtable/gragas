package coreapi_test

import (
	"context"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// claimRun is a claimedCommand as verify runs it: what the command answers on
// a side, by the text of the example it finds there, and every start.
type claimRun struct {
	world   *porttest.World
	ports   port.Ports
	ask     coreapi.ProjectAsk
	start   string
	answers map[string]model.Output
	started []model.TryCommand
}

// ranClaim is c, its command answering as a linter that names the rule on the
// bad example alone.
func ranClaim(t *testing.T, c claimedCommand) *claimRun {
	t.Helper()
	if c.pairs == nil {
		c.pairs = map[string]string{"1/good.go": "good\n", "1/bad.go": "bad\n"}
	}
	r := &claimRun{answers: map[string]model.Output{
		"good\n": {},
		"bad\n":  {Code: 1, Stdout: []byte("bad.go:1: (no-x)\n")},
	}}
	r.world, r.ports, r.ask, r.start = c.read(t)
	r.world.OnClaimCommand(func(try model.TryCommand) (model.Output, error) {
		r.started = append(r.started, try)
		placed := r.world.Prepared[len(r.world.Prepared)-1].Fixtures
		return r.answers[string(placed[len(placed)-1].Data)], nil
	})
	return r
}

// approve records this machine's yes to the one command shown.
func (r *claimRun) approve(t *testing.T) {
	t.Helper()
	shown, err := coreapi.ShowClaimCommands(t.Context(), r.ports, r.start, ".gragas/pin.json", r.ask)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := coreapi.ApproveClaimCommand(t.Context(), r.ports, r.start, ".gragas/pin.json", r.ask, shown[0].Digest); err != nil {
		t.Fatal(err)
	}
}

// claim is verify's answer for the one claim.
func (r *claimRun) claim(t *testing.T) model.VerifyClaim {
	t.Helper()
	got, err := coreapi.VerifyProject(t.Context(), r.ports, r.start, ".gragas/pin.json", r.ask)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Claims) != 1 {
		t.Fatalf("%d claims are answered", len(got.Claims))
	}
	return got.Claims[0]
}

// files are the project's files, by path.
func (r *claimRun) files(t *testing.T) (model.Root, map[string]string) {
	t.Helper()
	root, err := r.ports.Tree.Open(r.start)
	if err != nil {
		t.Fatal(err)
	}
	r.world.Track(root)
	entries, err := r.ports.Tree.List(root, "", model.Every)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, e := range entries {
		if e.Dir || e.Link {
			continue
		}
		data, err := r.ports.Tree.Read(root, e.Path)
		if err != nil {
			t.Fatal(err)
		}
		files[e.Path] = string(data)
	}
	return root, files
}

// atBase makes the project a repository whose main holds its files as change
// leaves them, the merge base of HEAD.
func (r *claimRun) atBase(t *testing.T, change func(files map[string]string)) {
	t.Helper()
	root, files := r.files(t)
	change(files)
	commit := strings.Repeat("b", 40)
	r.world.SeedRepo(root, porttest.Repo{
		Heads: map[string]porttest.Rev{"main": {Commit: commit, Files: maps.Clone(files)}},
		Bases: map[[2]string]string{{"main", "HEAD"}: commit},
	})
	r.ask.BaseRef = "main"
	r.ask.OpenHistory = func() (port.History, error) { return r.ports.History, nil }
}

// TestAClaimRunsOnlyWithAYesHere: away from CI only a person's recorded yes
// starts a command, whatever base is named (the same files at the base are no
// yes); with it each side runs behind the block, in a folder that holds the
// claim's file and one example, and the rule is proven.
// Planted failure: a named base stands for a yes where no CI is.
func TestAClaimRunsOnlyWithAYesHere(t *testing.T) {
	t.Parallel()
	r := ranClaim(t, plainCommand())
	r.atBase(t, func(map[string]string) {})
	got := r.claim(t)
	if got.Answer != model.VerifyNotChecked || !got.Unrun || !strings.Contains(got.Why, "verify approve") || len(r.started) != 0 {
		t.Fatalf("with no yes: %+v, started %d", got, len(r.started))
	}
	r.approve(t)
	if got = r.claim(t); got.Answer != model.ClaimProven || got.Unrun || got.Why != "" {
		t.Fatalf("with a yes: %+v", got)
	}
	sides := r.world.Prepared[len(r.world.Prepared)-2:]
	for i, want := range []string{"bad.go", "good.go"} {
		p := sides[i]
		if p.Level != model.Sandboxed || len(p.Fixtures) != 2 || p.Fixtures[0].Path != "lint.yml" ||
			string(p.Fixtures[0].Data) != "x: 1\n" || p.Fixtures[1].Path != want {
			t.Errorf("side %d is laid out as %+v", i, p)
		}
	}
	if try := r.started[0]; try.Program != "/tools/ktlint" || strings.Join(try.Args, "|") != "-a b|./bad.go" {
		t.Errorf("started %+v", try)
	}
}

// TestVerifyStartsNothingForAClaimOfARuleTheReleaseLacks: a command a person
// allowed is not started once its line names no rule of the release.
// Planted failure: the pin is refused, or the command runs.
func TestVerifyStartsNothingForAClaimOfARuleTheReleaseLacks(t *testing.T) {
	t.Parallel()
	r := ranClaim(t, plainCommand())
	r.approve(t)
	root, files := r.files(t)
	pin := strings.Replace(files[".gragas/pin.json"], `"rule":"go.errors.1"`, `"rule":"go.gone.1"`, 1)
	if pin == files[".gragas/pin.json"] {
		t.Fatal("the pin holds no claim to move")
	}
	if err := r.ports.Writer.Replace(root, ".gragas/pin.json", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	got, err := coreapi.VerifyProject(t.Context(), r.ports, r.start, ".gragas/pin.json", r.ask)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Claims) != 0 || len(r.started) != 0 {
		t.Errorf("answered %+v, started %d", got.Claims, len(r.started))
	}
}

// TestOnCIAClaimRunsOnlyAsTheMergeBaseHoldsIt: CI has no record, so a command
// runs where all its digest covers is the same at the merge base; a changed
// file is not run and moves no exit code, and a base that cannot be read runs
// nothing.
// Planted failure: a command new in the change is started on CI.
func TestOnCIAClaimRunsOnlyAsTheMergeBaseHoldsIt(t *testing.T) {
	t.Parallel()
	r := ranClaim(t, plainCommand())
	r.ask.CI = true
	if got := r.claim(t); got.Answer != model.VerifyNotChecked || !got.Unrun || len(r.started) != 0 {
		t.Fatalf("with no base: %+v", got)
	}
	r.atBase(t, func(files map[string]string) { files["lint.yml"] = "x: 0\n" })
	if got := r.claim(t); got.Answer != model.VerifyNotChecked || got.Unrun || !strings.Contains(got.Why, "merge base") || len(r.started) != 0 {
		t.Fatalf("changed since the base: %+v, started %d", got, len(r.started))
	}
	r.atBase(t, func(files map[string]string) { delete(files, ".gragas/pin.json") })
	if got := r.claim(t); got.Answer != model.VerifyNotChecked || got.Unrun || len(r.started) != 0 {
		t.Fatalf("new with the change: %+v", got)
	}
	r.atBase(t, func(map[string]string) {})
	if got := r.claim(t); got.Answer != model.ClaimProven {
		t.Fatalf("as at the base: %+v", got)
	}
	absent := plainCommand()
	absent.try = `["absent","{file}"]`
	fresh := ranClaim(t, absent)
	fresh.ask.CI = true
	fresh.atBase(t, func(files map[string]string) { delete(files, ".gragas/pin.json") })
	if got := fresh.claim(t); got.Unrun || !strings.Contains(got.Why, "on the base branch") {
		t.Errorf("new, its program missing: %+v", got)
	}
}

// besideOwnRules opts r's project into a folder of its own rules, the claim
// moved to the one own rule, which has one pair.
func (r *claimRun) besideOwnRules(t *testing.T) {
	t.Helper()
	root, files := r.files(t)
	pin := strings.Replace(files[".gragas/pin.json"], "{", `{"own":"own","name":"acme",`, 1)
	pin = strings.Replace(pin, `"rule":"go.errors.1"`, `"rule":"acme.errors.1"`, 1)
	for path, text := range map[string]string{
		".gragas/pin.json": pin,
		"own/dimensions.jsonl": `{"description":"layer","dimension_id":"layer","when_missing":"nothing"}
{"description":"part","dimension_id":"part","when_missing":"nothing"}
{"description":"concern","dimension_id":"concern","when_missing":"nothing"}
{"description":"kind","dimension_id":"kind","when_missing":"nothing"}
`,
		"own/tags.jsonl": `{"description":"Language","dimension_id":"layer","name":"Language","position":1,"tag_id":"language"}
{"description":"Acme","dimension_id":"part","name":"Acme","position":2,"tag_id":"acme"}
{"description":"Errors","dimension_id":"concern","name":"Errors","position":3,"tag_id":"acme.errors"}
`,
		"own/tag_relations.jsonl": `{"related_tag_id":"language","relation":"implies","tag_id":"acme"}
{"related_tag_id":"acme","relation":"implies","tag_id":"acme.errors"}
`,
		"own/language/acme/rules/errors.jsonl": `{"id":"acme.errors.1","statement":"Name the caller.","pairs":[{"number":1}]}` + "\n",
		"own/pairs/acme.errors.1/1/good.go":    "good\n",
		"own/pairs/acme.errors.1/1/bad.go":     "bad\n",
	} {
		if err := r.ports.Writer.Replace(root, path, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
}

// TestOnCIAClaimOfAnOwnRuleReadsTheFolderAtTheMergeBase: the own folder CI
// compares with is the commit's, never the one on disk.
// Planted failure: the base cannot be read, so no claim of such a project runs;
// or the disk's examples are compared with themselves.
func TestOnCIAClaimOfAnOwnRuleReadsTheFolderAtTheMergeBase(t *testing.T) {
	t.Parallel()
	r := ranClaim(t, plainCommand())
	r.besideOwnRules(t)
	r.ask.CI = true
	r.atBase(t, func(map[string]string) {})
	if got := r.claim(t); got.Answer != model.ClaimProven {
		t.Fatalf("as at the base: %+v", got)
	}
	r.started = nil
	r.atBase(t, func(files map[string]string) { files["own/pairs/acme.errors.1/1/bad.go"] = "bad before\n" })
	if got := r.claim(t); got.Answer != model.VerifyNotChecked || !strings.Contains(got.Why, "new or changed") || len(r.started) != 0 {
		t.Fatalf("the bad example changed: %+v, started %d", got, len(r.started))
	}
}

// TestAProofOfAProgramThatChangedIsNotRecorded: verify says what the run
// showed, and that nothing of it was kept.
// Planted failure: a proven answer with no record says nothing of it.
func TestAProofOfAProgramThatChangedIsNotRecorded(t *testing.T) {
	t.Parallel()
	r := ranClaim(t, plainCommand())
	r.approve(t)
	r.world.OnClaimCommand(func(model.TryCommand) (model.Output, error) {
		r.world.SeedClaimBinary("ktlint", "another")
		placed := r.world.Prepared[len(r.world.Prepared)-1].Fixtures
		return r.answers[string(placed[len(placed)-1].Data)], nil
	})
	if got := r.claim(t); got.Answer != model.ClaimProven || !strings.Contains(got.Why, "nothing was recorded") {
		t.Errorf("%+v", got)
	}
}

// TestAClaimIsNotRunWithoutASandbox: with no sandboxed level the command is
// not started at the isolated one.
// Planted failure: a missing block is run without.
func TestAClaimIsNotRunWithoutASandbox(t *testing.T) {
	t.Parallel()
	r := ranClaim(t, plainCommand())
	r.approve(t)
	r.world.SandboxMissing(model.Sandboxed)
	got := r.claim(t)
	if got.Answer != model.VerifyNotChecked || !got.Unrun || !strings.Contains(got.Why, "sandbox missing") || len(r.started) != 0 {
		t.Errorf("with no sandbox: %+v, started %d", got, len(r.started))
	}
}

// TestAnExampleNeverTakesAClaimsFile: an example that lies where a file of the
// claim does is not run.
// Planted failure: the example is laid over the linter's settings.
func TestAnExampleNeverTakesAClaimsFile(t *testing.T) {
	t.Parallel()
	c := plainCommand()
	c.pairs = map[string]string{"1/good/lint.yml": "good\n", "1/bad/lint.yml": "bad\n"}
	r := ranClaim(t, c)
	r.approve(t)
	got := r.claim(t)
	if got.Answer != model.VerifyNotChecked || !got.Unrun || !strings.Contains(got.Why, "file of the claim") || len(r.started) != 0 {
		t.Errorf("%+v, started %d", got, len(r.started))
	}
}

// TestOnlyAWholeWordOfTheBadExampleAloneProves: the rule's name has to stand
// whole in the bad side's output, the good side has to end with 0 and not say
// it, and a side that did not end by itself, or ends with the code of a program
// that was not started, is not judged.
// Planted failure: a part of a longer name, or a list printed on both sides,
// proves a rule; a program that was not found counts against the claim.
func TestOnlyAWholeWordOfTheBadExampleAloneProves(t *testing.T) {
	t.Parallel()
	said := func(code int, text string) model.Output { return model.Output{Code: code, Stdout: []byte(text)} }
	for name, tc := range map[string]struct {
		bad, good model.Output
		answer    string
	}{
		"in colour":           {said(1, "\x1b[31mno-x\x1b[0m: here"), said(0, ""), model.ClaimProven},
		"a longer name":       {said(1, "(no-x-cycle)"), said(0, ""), model.ClaimNotProven},
		"a path to it":        {said(1, "(other/no-x)"), said(0, ""), model.ClaimNotProven},
		"the bad ends with 0": {said(0, "(no-x)"), said(0, ""), model.ClaimNotProven},
		"the good says it":    {said(1, "(no-x)"), said(0, "rules: no-x"), model.ClaimNotProven},
		"the good ends 1":     {said(1, "(no-x)"), said(1, ""), model.ClaimNotProven},
		"the bad ends 126":    {said(126, "(no-x)"), said(0, ""), model.VerifyNotChecked},
		"the bad ends 127":    {said(127, ""), said(0, ""), model.VerifyNotChecked},
		"the good ends 127":   {said(1, "(no-x)"), said(127, ""), model.VerifyNotChecked},
		"a signal":            {said(-1, "(no-x)"), said(0, ""), model.VerifyNotChecked},
		"cut":                 {model.Output{Code: 1, Stdout: []byte("(no-x)"), Cut: true}, said(0, ""), model.VerifyNotChecked},
	} {
		r := ranClaim(t, plainCommand())
		r.approve(t)
		r.answers["bad\n"], r.answers["good\n"] = tc.bad, tc.good
		if got := r.claim(t); got.Answer != tc.answer || (tc.answer == model.ClaimNotProven) != strings.Contains(got.Why, "take `try` out") {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// journalled is the extra of every run the journal holds of the project.
func (r *claimRun) journalled(t *testing.T) string {
	t.Helper()
	root, err := r.ports.Tree.Open(r.start)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := r.ports.FileJournal.Runs(root)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, run := range runs {
		out = append(out, string(run.Extra))
	}
	return strings.Join(out, "\n")
}

// TestAClaimsStartAndRefusalAreJournalled: the journal says why a command was
// not started, and holds the start of one before it starts.
// Planted failure: the refusal not journalled; the run begun after the start,
// or not at all.
func TestAClaimsStartAndRefusalAreJournalled(t *testing.T) {
	t.Parallel()
	r := ranClaim(t, plainCommand())
	r.claim(t)
	if got := r.journalled(t); !strings.Contains(got, "holds no yes") || !strings.Contains(got, `"refused"`) {
		t.Errorf("the refusal is journalled as %q", got)
	}
	r = ranClaim(t, plainCommand())
	r.approve(t)
	var before []string
	r.world.OnClaimCommand(func(model.TryCommand) (model.Output, error) {
		before = append(before, r.journalled(t))
		return model.Output{}, nil
	})
	r.claim(t)
	if len(before) == 0 || !strings.Contains(before[0], `"read":"ktlint"`) {
		t.Errorf("when the command started the journal held %q", before)
	}
}

// settingOff is a sandbox that refuses the sandboxed level for the setting, in
// the product's own words.
type settingOff struct {
	port.Sandbox
	file string
}

func (s settingOff) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	if p.Level == model.Sandboxed {
		return model.Scratch{}, s
	}
	return s.Sandbox.Prepare(ctx, p)
}

func (s settingOff) Error() string { return model.SettingOff(s.file) }

func (settingOff) Unwrap() error { return port.ErrUnavailable }

// TestAClaimSaysTheWholeWayToTheSettingThroughTheCut: with the setting off and
// a settings path of 80 characters, verify's cut takes nothing from why the
// claim is not run.
// Planted failure: the cut names a folder where the settings file is meant.
func TestAClaimSaysTheWholeWayToTheSettingThroughTheCut(t *testing.T) {
	t.Parallel()
	file := "/home/someone/work/a-project-with-a-long-name/.config-of-gragas/the-setting.json"
	if len(file) != 80 {
		t.Fatalf("the path holds %d characters, want 80", len(file))
	}
	r := ranClaim(t, plainCommand())
	r.approve(t)
	r.ports.Sandbox = settingOff{r.ports.Sandbox, file}
	got := r.claim(t)
	want := "sandbox missing: " + model.SettingOff(file)
	if got.Answer != model.VerifyNotChecked || !got.Unrun || got.Why != want || len(r.started) != 0 {
		t.Errorf("with the setting off: %+v, started %d; want why %q", got, len(r.started), want)
	}
}
