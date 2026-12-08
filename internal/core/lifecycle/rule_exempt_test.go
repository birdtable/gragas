package lifecycle_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

// exemptBook is the fixture book with a second kind declared, and go.errors.1
// exempting the kind service under one path only.
func exemptBook() model.Book {
	b := book()
	b.Structure.Kinds = append(b.Structure.Kinds, model.ProgramKind{Slug: "platform-library"})
	b.Rules[0].Exemptions = []model.Exemption{{Paths: []string{"cmd/**"}, Kinds: []string{"service"}, Reason: "the commands"}}
	return b
}

func exemptReq(id, kind, reason string) model.EditRule {
	r := editReq(id)
	r.ExemptKind, r.ExemptReason = kind, reason
	return r
}

// TestAnExemptKindPlansOneRecordOfThatKindAndAnEditEntry: --exempt-kind with
// --exempt-reason plans one record appended to the rule's exemptions, the
// kind as a list of one and the reason quoted as the file needs it, with no
// before, an edit entry of the rule, and a line naming the kind and the
// reason. A kind the rule exempts only under some paths is not exempt
// everywhere, so it may be added.
// Planted failure: the record is the before, so format takes one out; or the
// kind is written bare, a text the schema refuses for a list.
func TestAnExemptKindPlansOneRecordOfThatKindAndAnEditEntry(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"platform-library", "service"} {
		p, err := lifecycle.PlanRuleEdit(exemptBook(), exemptReq("go.errors.1", kind, "no main: a library"), moment())
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if len(p.Delta.Changes) != 1 {
			t.Fatalf("%s: changes = %+v; want one record", kind, p.Delta.Changes)
		}
		want := "kinds: [" + kind + "]\nreason: \"no main: a library\""
		if c := p.Delta.Changes[0]; c.Entity != "rule:go.errors.1" || c.Field != "exemptions{}" || c.Before != "" || c.After != want {
			t.Errorf("%s: change = %+v; want the record %q as the after, and no before", kind, c, want)
		}
		if p.Record.Kind != "edit" || p.Record.Entity != "rule:go.errors.1" {
			t.Errorf("%s: entry = %+v; want an edit entry of the rule", kind, p.Record)
		}
		if got, w := lines(p), "exemptions of go.errors.1 gains the kind "+kind+": no main: a library"; !strings.Contains(got, w) {
			t.Errorf("%s: the plan says\n%s\nwant %q", kind, got, w)
		}
	}
}

// TestAnExemptKindIsRefusedWithAHintForEveryBadRequest: a kind the structure
// does not declare, a kind the rule exempts at every path already, a kind
// with no reason or a blank one, a reason with no kind, a reason over two
// lines and an exemption of a retired rule each end refused with a hint, and
// plan nothing.
// Planted failure: checkExempt is not called, so an unknown kind is written
// for validate to find later, and a second run writes the same kind twice.
func TestAnExemptKindIsRefusedWithAHintForEveryBadRequest(t *testing.T) {
	t.Parallel()
	exempt := func(b *model.Book) {
		b.Rules[0].Exemptions = append(b.Rules[0].Exemptions, model.Exemption{Kinds: []string{"service", "platform-library"}, Reason: "r"})
	}
	for name, tc := range map[string]struct {
		req  model.EditRule
		book func(*model.Book)
		want string
	}{
		"unknown kind":       {exemptReq("go.errors.1", "batch", "r"), nil, `"batch", which is not in the structure`},
		"a kind exempt":      {exemptReq("go.errors.1", "platform-library", "r"), exempt, "go.errors.1 already exempts the kind platform-library"},
		"a kind, no reason":  {exemptReq("go.errors.1", "service", ""), nil, "--exempt-kind service is given without a reason"},
		"a blank reason":     {exemptReq("go.errors.1", "service", "  "), nil, "without a reason"},
		"a reason, no kind":  {exemptReq("go.errors.1", "", "r"), nil, "--exempt-reason is given without --exempt-kind"},
		"a reason of lines":  {exemptReq("go.errors.1", "service", "a\nb"), nil, "more than one line"},
		"a retired rule":     {exemptReq("go.errors.2", "service", "r"), nil, "go.errors.2 is retired"},
		"a kind of no slugs": {exemptReq("go.errors.1", "Service", "r"), nil, `"Service", which is not in the structure`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := exemptBook()
			if tc.book != nil {
				tc.book(&b)
			}
			p, err := lifecycle.PlanRuleEdit(b, tc.req, moment())
			var ref *lifecycle.Refusal
			if !errors.As(err, &ref) {
				t.Fatalf("err = %v, plan = %+v; want a *Refusal", err, p.Delta.Changes)
			}
			if !strings.Contains(ref.Msg, tc.want) || ref.Hint == "" {
				t.Errorf("refusal = %+v; want it to say %q and carry a hint", ref, tc.want)
			}
		})
	}
}
