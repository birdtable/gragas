package project_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAPinAsksForFieldsAndALevelHoldsThem reads and writes back require and the
// four fields of a level line, in a project's pin and a package's, and refuses
// a require that asks for something no line holds, or that a package writes.
//
// Risk: a field is read and dropped when gragas writes the pin again, or a
// mistyped require asks for nothing unsaid.
func TestAPinAsksForFieldsAndALevelHoldsThem(t *testing.T) {
	t.Parallel()
	const line = `{"for":"all","is":"warn","reason":"r","owner":"o","approved_by":"a","review_by":"2027-01-31"}`
	pin := func(member string) string {
		return `{"format":1,"rulebooks":[{"name":"acme","source":"rulebook"}],"tags":["part:go"],` + member + `}`
	}
	p, err := project.ParsePin(pinNames(t), "pin.json", []byte(pin(`"level":[`+line+`],"require":["owner","review_by"]`)))
	if err != nil {
		t.Fatal(err)
	}
	data, err := project.RenderPin(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := project.ParsePin(pinNames(t), "pin.json", data)
	if err != nil {
		t.Fatal(err)
	}
	of, err := project.ParsePackagePin(pinNames(t), "web/.gragas/pin.json", "pin.json", []byte(`{"format":1,"level":[`+line+`]}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]model.Pin{"read": p, "written and read": again, "a package's": of} {
		k := got.Levels[0]
		if k.Reason != "r" || k.Owner != "o" || k.ApprovedBy != "a" || k.ReviewBy != "2027-01-31" {
			t.Errorf("%s: the level is %+v", name, k)
		}
	}
	if !slices.Equal(again.Require, []string{"owner", "review_by"}) {
		t.Errorf("require is %q", again.Require)
	}
	for name, c := range map[string]struct{ member, says string }{
		"an unknown field": {`"require":["colour"]`, `require names "colour", which no line holds: it takes reason, owner, approved_by and review_by`},
		"a field twice":    {`"require":["owner","owner"]`, "require names owner twice"},
		"an empty list":    {`"require":[]`, "at least one of reason, owner, approved_by and review_by"},
		"no list":          {`"require":"owner"`, "require must be a list of fields"},
		"a day of none":    {`"level":[{"for":"all","is":"warn","review_by":"2027-02-30"}]`, "a level's review_by must be a day, as YYYY-MM-DD"},
	} {
		_, err := project.ParsePin(pinNames(t), "pin.json", []byte(pin(c.member)))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal saying %q, got %v", name, c.says, err)
		}
	}
	_, err = project.ParsePackagePin(pinNames(t), "web/.gragas/pin.json", "pin.json", []byte(`{"format":1,"require":["owner"]}`))
	if err == nil || !strings.Contains(err.Error(), "is not a member of a package's pin") {
		t.Errorf("a package's require: %v", err)
	}
}

// TestWhoAsksForAFieldOfALine: a rulebook asks of the lines that touch a rule
// of its the project takes, the project of every line, and what both ask is
// said of both.
//
// Risk: a line that loosens a rulebook's rules is asked nothing because it
// names them by subject, tag or all; or one rulebook asks of another's lines.
func TestWhoAsksForAFieldOfALine(t *testing.T) {
	t.Parallel()
	rule := func(id string, books ...string) model.Rule {
		subject := strings.Split(id, ".")[1]
		return model.Rule{ID: model.RuleID(id), Books: books, Tags: []model.RuleTag{{Dimension: model.SubjectDimension, Tag: model.SubjectDimension + "." + subject}}}
	}
	own := rule("ours.errors.1")
	own.Own = true
	book := model.Book{
		Rules: []model.Rule{rule("sec.secrets.1", "sec"), rule("web.errors.1", "web"), own},
		Asks: []model.BookAsks{
			{Rulebook: "sec", Require: []string{"approved_by", "owner"}},
			{Rulebook: "web", Require: []string{"owner"}},
		},
	}
	book.Vocabulary = model.Vocabulary{Tags: []model.VocabularyTag{
		{ID: "kind.cli", Dimension: model.KindDimension, Implies: []string{"host.terminal"}},
		{ID: "host.terminal", Dimension: "host"},
	}}
	scoped := func(id string, scope model.RuleScope) model.Rule {
		r := rule(id, "sec")
		r.Scope = &scope
		return r
	}
	book.Rules = append(book.Rules, scoped("sec.flags.1", model.RuleScope{Kinds: []string{"service"}}), scoped("sec.output.1", model.RuleScope{Tags: []string{"host:terminal"}}))
	asking := project.AskingOf(model.Pin{Require: []string{"reason"}}, book)
	said := func(asked []project.Asked) []string {
		out := []string{}
		for _, a := range asked {
			out = append(out, a.Field+": "+a.By())
		}
		return out
	}
	sec := []string{"reason: the project asks", "owner: the rulebook sec asks", "approved_by: the rulebook sec asks"}
	web := []string{"reason: the project asks", "owner: the rulebook web asks"}
	both := []string{"reason: the project asks", "owner: the rulebooks sec and web ask", "approved_by: the rulebook sec asks"}
	none := []string{"reason: the project asks"}
	// a pin of one rulebook writes its rules with no name before the id, as
	// the project's own are written
	one := project.AskingOf(model.Pin{Rulebook: "acme"}, model.Book{Identity: model.RulebookIdentity{Require: []string{"owner"}}, Rules: []model.Rule{rule("go.a.1"), own}})
	if got := said(one.Level(model.PinLevel{For: "rule:ours.errors.1"})); len(got) != 0 {
		t.Errorf("a level of an own rule: asked %q, want nothing", got)
	}
	if got := said(one.Level(model.PinLevel{For: "rule:go.a.1"})); !slices.Equal(got, []string{"owner: the rulebook acme asks"}) {
		t.Errorf("a level of the one rulebook's rule: asked %q", got)
	}
	for name, c := range map[string]struct{ got, want []string }{
		"a skip of a rule":      {said(asking.Skip(model.Skip{Rule: "sec.secrets.1"})), sec},
		"a skip of an own rule": {said(asking.Skip(model.Skip{Rule: "ours.errors.1"})), none},
		"a skip of a subject":   {said(asking.Skip(model.Skip{Subject: "errors"})), web},
		"a skip of a part":      {said(asking.Skip(model.Skip{Tag: "part:sec"})), sec},
		"a skip of a kind":      {said(asking.Skip(model.Skip{Tag: "kind:service"})), sec},
		"a skip of a tag":       {said(asking.Skip(model.Skip{Tag: "host:terminal"})), sec},
		"a skip that implies":   {said(asking.Skip(model.Skip{Tag: "kind:cli"})), sec},
		"a skip of no tag":      {said(asking.Skip(model.Skip{Tag: "part:nil"})), none},
		"a change":              {said(asking.Change(model.PinChange{Rule: "web.errors.1"})), web},
		"a level of all":        {said(asking.Level(model.PinLevel{For: "all"})), both},
		"a level of the new":    {said(asking.Level(model.PinLevel{For: "new"})), both},
		"a level of a book":     {said(asking.Level(model.PinLevel{For: "book:sec"})), sec},
		"a level of a rule":     {said(asking.Level(model.PinLevel{For: "rule:web.errors.1"})), web},
		"a level of a subject":  {said(asking.Level(model.PinLevel{For: "subject:secrets"})), sec},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: asked %q, want %q", name, c.got, c.want)
		}
	}
}

// TestARefusedSkipShowsTheLineToFillIn: a line a command would write without a
// field that is asked for is refused in words that name the field and who asks,
// and is shown with what to fill in.
func TestARefusedSkipShowsTheLineToFillIn(t *testing.T) {
	t.Parallel()
	asking := project.AskingOf(model.Pin{Require: []string{"approved_by", "review_by"}}, model.Book{})
	err := asking.RefuseSkip(model.Skip{Rule: "go.a.1", Reason: "r", Owner: "o"})
	refused, ok := errors.AsType[*project.WaiveRefused](err)
	if !ok {
		t.Fatalf("got %v, want the refusal", err)
	}
	const says = "a skip of go.a.1 needs approved_by, which the project asks for, and review_by, which the project asks for"
	const shows = `{"rule": "go.a.1", "reason": "r", "owner": "o", "approved_by": "<who agreed>", "review_by": "<YYYY-MM-DD>"}`
	if refused.Msg != says || !strings.HasSuffix(refused.Hint, shows) {
		t.Errorf("refused %q, hint %q", refused.Msg, refused.Hint)
	}
	if err := asking.RefuseSkip(model.Skip{Rule: "go.a.1", ApprovedBy: "a", ReviewBy: "2027-01-31"}); err != nil {
		t.Errorf("a whole line: %v", err)
	}
	// a listed name in each word of the line, the rule too, is shown by neither
	err = asking.RefuseSkip(model.Skip{Rule: "zorbquux.a.1", Reason: "for zorbquux", Owner: "zorbquux", ApprovedBy: "zorbquux", In: []string{"zorbquux/x"}})
	if refused, ok = errors.AsType[*project.WaiveRefused](err); !ok {
		t.Fatalf("got %v, want the refusal", err)
	}
	refused.Mask(func(s string) string { return strings.ReplaceAll(s, "zorbquux", "[masked]") })
	if said := refused.Msg + refused.Hint; strings.Contains(said, "zorbquux") || !strings.Contains(refused.Hint, `"rule": "[masked].a.1"`) {
		t.Errorf("refused %q, hint %q", refused.Msg, refused.Hint)
	}
}
