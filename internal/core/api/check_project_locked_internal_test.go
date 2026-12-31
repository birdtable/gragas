package coreapi

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// lockedProject is a project on a rulebook that locks go.a.1, a must rule that
// the stand-in tool holds with a number, and go.b.1 which it does not.
func lockedProject(edit func(*lockedCheck)) lockedCheck {
	rule := func(id string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Strength: model.Must,
			Tags:     []model.RuleTag{{Dimension: model.SubjectDimension, Tag: model.SubjectDimension + ".errors"}},
			Bindings: []model.Binding{{Tool: "standin", Key: id, Value: int64(10), Severity: model.SeverityError}}}
	}
	c := lockedCheck{
		l:     project.Loaded{PinPath: ".gragas/pin.json", Pin: model.Pin{Rulebook: "acme", Name: "billing"}},
		book:  model.Book{Rules: []model.Rule{rule("go.a.1"), rule("go.b.1")}, Identity: model.RulebookIdentity{Lock: []string{"go.a.1"}}},
		repo:  fstest.MapFS{},
		today: "2027-01-01",
		mask:  func(s string) string { return s },
	}
	if edit != nil {
		edit(&c)
	}
	return c
}

// lockedSays is what check says of c: its findings and what it lists.
func lockedSays(t *testing.T, c lockedCheck) (found, listed []string) {
	t.Helper()
	w := porttest.NewWorld(t)
	c.root = w.Seed("project", nil)
	p := porttest.NewStandinPlugin()
	w.PluginsOf().Install(string(c.root), model.PluginRef{Name: p.Facts.Name, Version: p.Facts.Version}, p)
	c.plugins = w.Ports().Plugins
	out, err := lockedChecks(context.Background(), c, model.ProjectCheck{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range out.Findings {
		if f.Kind != model.GateLockedRule || !f.Fails() {
			t.Errorf("a finding of kind %q that fails %t", f.Kind, f.Fails())
		}
		found = append(found, f.Msg)
	}
	return found, out.Exempt
}

// paired is edit on a project whose pin pairs ours.a.9 with go.a.1.
func paired(t *testing.T, edit func(*lockedCheck)) func(*lockedCheck) {
	t.Helper()
	return func(c *lockedCheck) {
		edit(c)
		c.l.Pin.Same = []model.PinPair{{Old: "ours.a.9", New: "go.a.1"}}
		book, _, _, err := booksAgree(context.Background(), port.Ports{}, c.l, c.today, c.book)
		if err != nil {
			t.Fatal(err)
		}
		c.book = book
	}
}

// TestEachWayRoundALockedRuleFails: not taking it, a skip, a waiver, a lower
// level, a looser change, a weaker own line, a wait and an own rule in its
// place each fail, and what is as strict or has ended does not.
//
// Risk: one way round a locked rule passes, so the lock holds nothing.
func TestEachWayRoundALockedRuleFails(t *testing.T) {
	t.Parallel()
	const head = "go.a.1 is locked by the rulebook acme, and "
	skip := func(s model.Skip) func(*lockedCheck) {
		return func(c *lockedCheck) { c.l.Pin.Skips = []model.Skip{s} }
	}
	level := func(k model.PinLevel) func(*lockedCheck) {
		return func(c *lockedCheck) { c.l.Pin.Levels = []model.PinLevel{k} }
	}
	change := func(tool string, value any) func(*lockedCheck) {
		return func(c *lockedCheck) {
			c.book.Rules[0].Bindings[0].Tool = tool
			c.book.Rules[0].Bindings[0].Value = map[bool]any{true: "strict", false: int64(10)}[isText(value)]
			c.l.Pin.Changes = []model.PinChange{{Rule: "go.a.1", Value: value, Reason: "r"}}
		}
	}
	waits := func(row model.LockWait) func(*lockedCheck) {
		return func(c *lockedCheck) { c.l.Records.Lock = &model.LockRecord{Waits: []model.LockWait{row}} }
	}
	under := func(row model.LockWait) func(*lockedCheck) {
		return func(c *lockedCheck) {
			c.book.Rules[0].Aliases = []model.RuleID{"go.a.0"}
			waits(row)(c)
		}
	}
	at := func(value int64) *model.LockSetting {
		return &model.LockSetting{Severity: model.SeverityError, Value: value}
	}
	// a row that says of itself that it holds no less than the release
	marked := func(tool string, held *model.LockSetting) model.LockWait {
		return model.LockWait{Rule: "go.a.1", Tool: tool, Key: "go.a.1", Since: "2026-12-01", Held: held, Waiting: *at(10), Looser: true}
	}
	words := func(value any, k model.PinChange) func(*lockedCheck) {
		return func(c *lockedCheck) {
			k.Rule, k.Value = "go.a.1", value
			c.l.Pin.Changes = []model.PinChange{k}
		}
	}
	const sentence = "Pass every error up as it is."
	const anew = head + "the line of change words it anew, and nobody can say that the new words are as strict"
	examples := &model.PinExamples{Good: "ex/good.go", Bad: "ex/bad.go"}
	for name, c := range map[string]struct {
		edit func(*lockedCheck)
		want []string
	}{
		"nothing": {nil, nil},
		"not taken": {func(c *lockedCheck) { c.l.Pin.Take = []model.Take{{Rule: "go.b.1"}} },
			[]string{head + "this project does not take it"}},
		"taken in a folder": {func(c *lockedCheck) { c.l.Pin.Take = []model.Take{{Subject: "errors", In: []string{"lib"}}} },
			[]string{head + "this project takes it only in lib"}},
		"a skip of the rule":  {skip(model.Skip{Rule: "go.a.1"}), []string{head + "the line of skip for go.a.1 leaves it out"}},
		"a skip of a subject": {skip(model.Skip{Subject: "errors"}), []string{head + "the line of skip for subject errors leaves it out"}},
		"a skip of a part":    {skip(model.Skip{Tag: "part:go"}), []string{head + "the line of skip for tag part:go leaves it out"}},
		"a skip that implies": {func(c *lockedCheck) {
			c.book.Vocabulary = model.Vocabulary{Tags: []model.VocabularyTag{
				{ID: "kind.cli", Dimension: model.KindDimension, Implies: []string{"part.go"}},
				{ID: "part.go", Dimension: "part"},
			}}
			c.l.Pin.Skips = []model.Skip{{Tag: "kind:cli"}}
		}, []string{head + "the line of skip for tag kind:cli leaves it out"}},
		"a skip in a folder": {skip(model.Skip{Rule: "go.a.1", In: []string{"lib"}}), []string{head + "the line of skip for go.a.1 leaves it out in lib"}},
		"a skip that ended":  {skip(model.Skip{Rule: "go.a.1", Until: "2026-12-31"}), nil},
		"a skip of another":  {skip(model.Skip{Rule: "go.b.1"}), nil},
		"a waiver": {func(c *lockedCheck) {
			c.repo = fstest.MapFS{project.ExemptionsFile: {Data: []byte(`{"exemptions":[{"rule":"go.a.1","path":"lib","expires":"2027-06-30"}]}`)}}
		}, []string{head + "a row of " + project.ExemptionsFile + " waives it until 2027-06-30"}},
		"a waiver under an old id": {waived("go.a.0 2027-06-30"), []string{head + "a row of " + project.ExemptionsFile + " waives it until 2027-06-30"}},
		"a waiver under each id":   {waived("go.a.0 2027-09-30", "go.a.1 2027-06-30"), []string{head + "a row of " + project.ExemptionsFile + " waives it until 2027-09-30"}},
		"report for all":           {level(model.PinLevel{For: "all", Is: model.LoudReport}), []string{head + "the line of level for all has it at report"}},
		"warn by subject":          {level(model.PinLevel{For: "subject:errors", Is: model.LoudWarn}), []string{head + "the line of level for subject:errors has it at warn"}},
		"error":                    {level(model.PinLevel{For: "all", Is: model.LoudError}), nil},
		"report for the new":       {level(model.PinLevel{For: "new", Is: model.LoudReport}), nil},
		"a package's level": {func(c *lockedCheck) {
			c.l.Packages = []project.PackagePin{{Folder: "lib", Path: "lib/.gragas/pin.json", Pin: model.Pin{Levels: []model.PinLevel{{For: "all", Is: model.LoudReport}}}}}
		}, []string{head + "the line of level for all has it at report in lib"}},
		"a looser change":                   {change("standin", int64(20)), []string{head + "the line of change gives standin go.a.1 a looser value"}},
		"a stricter change":                 {change("standin", int64(5)), nil},
		"another sentence":                  {words(nil, model.PinChange{Sentence: sentence}), []string{anew}},
		"other examples":                    {words(nil, model.PinChange{Examples: examples}), []string{anew}},
		"a stricter change with a sentence": {words(int64(5), model.PinChange{Sentence: sentence}), []string{anew}},
		"another reason":                    {words(nil, model.PinChange{ReasonText: "Ours."}), nil},
		"a change nobody can rank": {change("standin", "loose"),
			[]string{head + "standin can't say the line of change gives standin go.a.1 a value as strict, so it is not held"}},
		"a change and no plugin": {change("lint-z", int64(5)),
			[]string{head + "lint-z could not be asked, so the line of change for lint-z go.a.1 is not held"}},
		"a weaker line": {func(c *lockedCheck) {
			c.weaker = map[ownWeaker]bool{{rule: "go.a.1", file: ".lint.yml", line: 3}: true}
		},
			[]string{head + ".lint.yml has a weaker line for it"}},
		"an unsure line": {func(c *lockedCheck) {
			c.weaker = map[ownWeaker]bool{{rule: "go.a.1", file: ".lint.yml", unsure: true}: true}
		}, []string{head + ".lint.yml has a line for it that may be weaker, so it is not held"}},
		"a wait": {waits(model.LockWait{Rule: "go.a.1", Since: "2026-12-01"}), []string{head + "it waits since 2026-12-01"}},
		// the row's own mark is a hand's to write, so it is not read
		"marked, held by nothing": {waits(marked("standin", nil)), []string{head + "it waits since 2026-12-01"}},
		"marked, held off":        {waits(marked("standin", &model.LockSetting{Severity: model.SeverityOff})), []string{head + "it waits since 2026-12-01"}},
		"marked, held looser":     {waits(marked("standin", at(20))), []string{head + "it waits since 2026-12-01"}},
		"a wait that is stricter": {waits(marked("standin", at(5))), nil},
		"a wait and no plugin": {waits(marked("lint-z", at(5))),
			[]string{head + "lint-z could not be asked, so what holds lint-z go.a.1 while it waits is not held"}},
		"a wait under an old id": {under(model.LockWait{Rule: "go.a.0", Since: "2026-12-01"}), []string{head + "it waits since 2026-12-01"}},
		// the build asks for a value in force by the rule's id now
		"held under an old id": {under(model.LockWait{Rule: "go.a.0", Since: "2026-12-01", Held: at(20)}), nil},
		// a pair of the pin is one more way for a line to reach a rule
		"a waiver by a pair": {paired(t, func(c *lockedCheck) {
			c.repo = fstest.MapFS{project.ExemptionsFile: {Data: []byte(`{"exemptions":[{"rule":"ours.a.9","path":"lib","expires":"2027-06-30"}]}`)}}
		}), []string{head + "a row of " + project.ExemptionsFile + " waives it until 2027-06-30"}},
		"a skip by a pair": {paired(t, skip(model.Skip{Rule: "ours.a.9"})), []string{head + "the line of skip for ours.a.9 leaves it out"}},
		"taken by a pair":  {paired(t, func(c *lockedCheck) { c.l.Pin.Take = []model.Take{{Rule: "ours.a.9"}, {Rule: "go.b.1"}} }), nil},
		"taken in a folder by a pair": {paired(t, func(c *lockedCheck) { c.l.Pin.Take = []model.Take{{Rule: "ours.a.9", In: []string{"lib"}}} }),
			[]string{head + "this project takes it only in lib"}},
		"a level by a pair": {paired(t, level(model.PinLevel{For: "rule:ours.a.9", Is: model.LoudReport})),
			[]string{head + "the line of level for rule:ours.a.9 has it at report"}},
		"a change by a pair": {paired(t, func(c *lockedCheck) {
			c.l.Pin.Changes = []model.PinChange{{Rule: "ours.a.9", Value: int64(20), Reason: "r"}}
		}), []string{head + "the line of change gives standin go.a.1 a looser value"}},
		"an own rule in its place": {func(c *lockedCheck) {
			c.replaced = []replacedRule{{rule: c.book.Rules[0], by: "ours.a.1", reason: "r"}}
			c.book.Rules = c.book.Rules[1:]
		}, []string{head + "the own rule ours.a.1 replaces it"}},
		// where the release has the rule at a level, that level is the measure
		"at the release's warn":    {releasedAt(model.Must, model.SeverityError, model.LoudWarn, ""), nil},
		"at the release's report":  {releasedAt(model.Must, model.SeverityError, model.LoudReport, ""), nil},
		"a line at the same level": {releasedAt(model.Must, model.SeverityError, model.LoudWarn, model.LoudWarn), nil},
		"a line below the release's": {releasedAt(model.Must, model.SeverityError, model.LoudWarn, model.LoudReport),
			[]string{head + "the line of level for all has it at report"}},
		"a warning rule raised to error": {releasedAt(model.Should, model.SeverityWarning, model.LoudError, model.LoudWarn),
			[]string{head + "the line of level for all has it at warn"}},
	} {
		found, _ := lockedSays(t, lockedProject(c.edit))
		if !slices.Equal(found, c.want) {
			t.Errorf("%s: check says %q, want %q", name, found, c.want)
		}
	}
	// a project in a folder keeps its lock there
	c := lockedProject(waits(model.LockWait{Rule: "go.a.1", Since: "2026-12-01"}))
	c.l.Folder = "svc"
	if ways := (lockedWays{lockedCheck: c}).waiting(c.book.Rules[0]); len(ways) != 1 || ways[0].file != "svc/"+project.LockPath {
		t.Errorf("a wait in a folder is found in %v", ways)
	}
}

// waived renames go.a.1 from go.a.0 and has a row of the exemptions file for
// each of rows, an id and the day it ends.
func waived(rows ...string) func(*lockedCheck) {
	return func(c *lockedCheck) {
		c.book.Rules[0].Aliases = []model.RuleID{"go.a.0"}
		each := make([]string, len(rows))
		for i, row := range rows {
			rule, until, _ := strings.Cut(row, " ")
			each[i] = `{"rule":"` + rule + `","path":"lib","expires":"` + until + `"}`
		}
		c.repo = fstest.MapFS{project.ExemptionsFile: {Data: []byte(`{"exemptions":[` + strings.Join(each, ",") + `]}`)}}
	}
}

// releasedAt has go.a.1 at is in the release, and a line of the project at line,
// none for "".
func releasedAt(strength model.Strength, severity model.Severity, is, line model.Loudness) func(*lockedCheck) {
	return func(c *lockedCheck) {
		c.book.Rules[0].Strength, c.book.Rules[0].Level = strength, is
		c.book.Rules[0].Bindings[0].Severity = severity
		if line != "" {
			c.l.Pin.Levels = []model.PinLevel{{For: "all", Is: line}}
		}
	}
}

func isText(v any) bool {
	_, ok := v.(string)
	return ok
}

// TestOnlyALineOfAllowOpensALockedRule: it opens one rule for the project of
// its name up to and on its day, and nothing else.
//
// Risk: an opening holds for another project or rule, or past its day.
func TestOnlyALineOfAllowOpensALockedRule(t *testing.T) {
	t.Parallel()
	open := model.Allow{Rule: "go.a.1", Project: "billing", Reason: "a move", Until: "2027-01-01"}
	for name, c := range map[string]struct {
		line       func(*model.Allow)
		day, named string
		opens      bool
	}{
		"on its day":           {nil, "2027-01-01", "billing", true},
		"past its day":         {nil, "2027-01-02", "billing", false},
		"with no day":          {nil, "", "billing", false},
		"another project":      {nil, "2027-01-01", "web", false},
		"a project of no name": {func(a *model.Allow) { a.Project = "" }, "2027-01-01", "", false},
		"another rule":         {func(a *model.Allow) { a.Rule = "go.b.1" }, "2027-01-01", "billing", false},
	} {
		line := open
		if c.line != nil {
			c.line(&line)
		}
		found, listed := lockedSays(t, lockedProject(func(k *lockedCheck) {
			k.today, k.l.Pin.Name = c.day, c.named
			k.book.Identity.Allow = []model.Allow{line}
			k.l.Pin.Take = []model.Take{{Rule: "go.b.1"}}
		}))
		var want []string
		if c.opens {
			want = []string{"go.a.1 is locked by the rulebook acme and opened for this project until 2027-01-01: a move"}
		}
		if !slices.Equal(listed, want) || (len(found) == 0) != c.opens {
			t.Errorf("%s: check says %q and lists %q", name, found, listed)
		}
	}
	// other words are opened as every way round is
	said, listed := lockedSays(t, lockedProject(func(k *lockedCheck) {
		k.book.Identity.Allow = []model.Allow{open}
		k.l.Pin.Changes = []model.PinChange{{Rule: "go.a.1", Sentence: "Pass every error up as it is."}}
	}))
	if len(said) != 0 || len(listed) != 1 {
		t.Errorf("an opened rule with other words: %q and lists %q", said, listed)
	}
	// it opens its own rule alone
	found, _ := lockedSays(t, lockedProject(func(k *lockedCheck) {
		k.book.Identity.Lock = []string{"subject:errors"}
		k.book.Identity.Allow = []model.Allow{open}
		k.l.Pin.Skips = []model.Skip{{Subject: "errors"}}
	}))
	if len(found) != 1 || found[0] != "go.b.1 is locked by the rulebook acme, and the line of skip for subject errors leaves it out" {
		t.Errorf("an opening of one rule of two: %q", found)
	}
}
