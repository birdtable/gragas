package run_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/run"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// listed is a made-up name on a made-up names list.
const listed = "zorbquux"

// cut hides the name and leaves the text around it, as a list that holds a
// pattern does; whole hides all of a text that says it, as a list that holds
// the name's hash does.
func cut(s string) string { return strings.ReplaceAll(s, listed, "<name>") }

func whole(s string) string {
	if strings.Contains(s, listed) {
		return "<name>"
	}
	return s
}

// planned answers its plans one after the other: the first to a preview, and
// each next one to an apply as the plan that moved. With none left an apply is
// done, and agreed is the digest it was given.
type planned struct {
	plans     []model.Plan
	agreed    []model.Digest
	confirmed string
	applied   int
}

func (c *planned) Preview(context.Context) (coreapi.Outcome, bool) {
	return coreapi.Outcome{Plan: c.plans[0]}, true
}

func (c *planned) Apply(_ context.Context, agreed model.Digest) coreapi.Outcome {
	c.agreed = append(c.agreed, agreed)
	if len(c.plans) > 1 {
		c.plans = c.plans[1:]
		return coreapi.Outcome{Moved: true, Plan: c.plans[0]}
	}
	c.applied++
	out := coreapi.Outcome{Word: model.Done, Run: "r1", Plan: c.plans[0]}
	for _, f := range c.plans[0].Files {
		out.Changes = append(out.Changes, f.Path)
	}
	return out
}

func (c *planned) Confirm(name string) { c.confirmed = name }

// saying is a plan of one section, whose digest is d.
func saying(d model.Digest, title string, lines ...string) model.Plan {
	return model.Plan{Digest: d, Sections: []model.Section{{Title: title, Lines: lines}},
		Files: []model.Target{{Path: "a.yaml", Before: "x"}}}
}

// drawn is every line h drew of a plan, said or in the closing screen.
func (h *host) drawn() []string {
	out := slices.Clone(h.said)
	for _, b := range h.lead {
		switch x := b.(type) {
		case model.Heading:
			out = append(out, x.Text)
		case model.List:
			for _, it := range x.Items {
				out = append(out, "  "+it)
			}
		}
	}
	return out
}

// TestAPlanIsDrawnUnderTheNamesList: a section's title and lines are drawn in
// their shown form, or masked where they have none; the verb of a file stands,
// its path is masked part by part, and each file keeps its row though two read
// the same.
//
// Risk: a plan says a listed name on the screen or in the answer's changes.
// Planted: planBlocks or wouldWrite without the mask.
func TestAPlanIsDrawnUnderTheNamesList(t *testing.T) {
	t.Parallel()
	p := model.Plan{
		Sections: []model.Section{
			{Title: "left out by " + listed, Lines: []string{"adds " + listed + " and more", "plain"},
				Shown: &model.Section{Title: "left out by <name>", Lines: []string{"adds <name> and more", "plain"}}},
			{Title: "notes", Lines: []string{"about " + listed, "over", listed + " again"},
				Shown: &model.Section{Lines: []string{"about " + listed, ""}}},
		},
		Files: []model.Target{{Path: "rules/" + listed + "/a.yaml", Before: "x"}, {Path: "rules/" + listed + "/a.yaml", Before: "x"}, {Path: listed, Before: "x", Delete: true}},
	}
	h := &host{}
	run.Run(t.Context(), h, plan(&planned{plans: []model.Plan{p}}, func(p *run.Plan) { p.Mask = whole }))
	want := []string{"left out by <name>", "  adds <name> and more", "  plain", "notes", "  <name>", "  over", "  <name>",
		"what is written where", "  replace rules/<name>/a.yaml", "  replace rules/<name>/a.yaml", "  remove <name>"}
	if got := h.drawn(); !slices.Equal(got, want) {
		t.Errorf("drawn:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if want := []string{"would replace rules/<name>/a.yaml", "would replace rules/<name>/a.yaml", "would remove <name>"}; !slices.Equal(h.changes, want) {
		t.Errorf("changes = %q, want %q", h.changes, want)
	}
}

// TestANameOverTwoWordsIsHiddenInTheFinishedLine: a shown form masked word by
// word can still hold a listed name of two words, side by side. The finished
// line is masked once more.
//
// Risk: a plan says a listed name that no single word of it holds. Planted: a
// shown line drawn as it was made.
func TestANameOverTwoWordsIsHiddenInTheFinishedLine(t *testing.T) {
	t.Parallel()
	pair := func(s string) string { return strings.ReplaceAll(s, "zorb quux", "<name>") }
	made := saying("d1", "Plugin standin@1.1.0", "install: add zorb quux")
	made.Sections[0].Shown = &model.Section{Lines: []string{"install: add zorb quux"}}
	h := &host{}
	run.Run(t.Context(), h, plan(&planned{plans: []model.Plan{made}}, func(p *run.Plan) { p.Mask = pair }))
	if got := h.drawn(); !slices.Contains(got, "  install: add <name>") || strings.Contains(strings.Join(got, "\n"), "zorb quux") {
		t.Errorf("drawn:\n%s", strings.Join(got, "\n"))
	}
}

// TestAPlanWithAHiddenLineIsNotAskedOf: where the list changes a section's
// title or a line of it, in whole or in part, the plan is shown and nothing is
// asked; a file's row, the record's too, stops the question where no part of
// its path stands. --apply applies.
//
// Risk: a person says yes to words they were not shown. Planted: the question
// asked whatever the mask changed; a file's row judged by its whole path; the
// record's row not judged.
func TestAPlanWithAHiddenLineIsNotAskedOf(t *testing.T) {
	t.Parallel()
	file := saying("d", "what changes", "one rule")
	file.Files[0].Path = listed + "/a.yaml"
	at := func(path string) model.Plan {
		p := saying("d", "what changes", "one rule")
		p.Files[0].Path = path
		return p
	}
	record := at("a.yaml")
	record.Record = &model.Target{Path: listed + ".jsonl", Append: true}
	spans := func(s string) string { return strings.ReplaceAll(s, "zorb/quux", "<name>") }
	shown := saying("d", "what changes", `adds "\n`+listed+`"`)
	shown.Sections[0].Shown = &model.Section{Title: "what changes", Lines: []string{`adds "<name>"`}}
	for name, c := range map[string]struct {
		plan  model.Plan
		mask  func(string) string
		asked bool
	}{
		"a title":                     {saying("d", "what "+listed+" changes", "one rule"), cut, false},
		"a line in part":              {saying("d", "what changes", "one rule", "adds "+listed), cut, false},
		"a line in whole":             {saying("d", "what changes", "one rule", "adds "+listed), whole, false},
		"a shown form that differs":   {shown, func(s string) string { return s }, false},
		"a path said as a line":       {saying("d", "what is written where", "replace "+listed+"/a.yaml"), cut, false},
		"a file's row alone":          {file, whole, true},
		"a file at the top, whole":    {at(listed + ".yaml"), whole, false},
		"a file at the top, in part":  {at(listed + ".yaml"), cut, false},
		"every part of a path":        {at(listed + "/" + listed + ".yaml"), cut, false},
		"the record at the top":       {record, cut, false},
		"a name over a whole path":    {at("zorb/quux"), spans, false},
		"a name over two of three":    {at("zorb/quux/a.yaml"), spans, true},
		"a list that hides nothing":   {saying("d", "what changes", "one rule"), whole, true},
		"no list, and a name in line": {saying("d", "what changes", "adds "+listed), nil, true},
	} {
		ch, h := &planned{plans: []model.Plan{c.plan}}, &host{answers: []string{"y"}}
		run.Run(t.Context(), h, plan(ch, func(p *run.Plan) { p.Ask, p.Mask = true, c.mask }))
		if got := len(h.asked) == 1; got != c.asked || (ch.applied == 1) != c.asked {
			t.Errorf("%s: asked %q, applied %d times", name, h.asked, ch.applied)
		}
		if len(h.said) == 0 {
			t.Errorf("%s: the plan was not shown", name)
		}
		if !c.asked && (h.ended.Word != model.Declined || h.ended.Next != "gragas test --apply" ||
			h.ended.What != "nothing was asked and nothing was changed: a line of this plan can't be shown under the names list") {
			t.Errorf("%s: ended %+v", name, h.ended)
		}
		ch, h = &planned{plans: []model.Plan{c.plan}}, &host{}
		run.Run(t.Context(), h, plan(ch, func(p *run.Plan) { p.Applying, p.Mask = true, c.mask }))
		if ch.applied != 1 || h.ended.Word != model.Done {
			t.Errorf("%s: --apply ended %+v, applied %d times", name, h.ended, ch.applied)
		}
	}
}

// TestAPlanThatMovedIsJudgedAgain: the plan drawn after a yes is held to the
// list as the first was.
//
// Risk: the first plan hides nothing, the second does, and the second question
// is asked. Planted: the plan judged once, before the loop.
func TestAPlanThatMovedIsJudgedAgain(t *testing.T) {
	t.Parallel()
	ch := &planned{plans: []model.Plan{saying("d1", "what changes", "one rule"), saying("d2", "what changes", "adds "+listed)}}
	h := &host{answers: []string{"y", "y"}}
	run.Run(t.Context(), h, plan(ch, func(p *run.Plan) { p.Ask, p.Mask = true, cut }))
	if len(h.asked) != 1 || ch.applied != 0 || !slices.Equal(ch.agreed, []model.Digest{"d1"}) || h.ended.Word != model.Declined {
		t.Errorf("asked %q, agreed %q, applied %d times, ended %+v", h.asked, ch.agreed, ch.applied, h.ended)
	}
	if got := h.drawn(); !slices.Contains(got, "  adds <name>") || strings.Contains(strings.Join(got, "\n"), listed) {
		t.Errorf("drawn %q", got)
	}
}

// TestTheFilesAreSaidOnceUnderAHiddenTitle: a plan that says its files in a
// section of its own says them there alone, whatever the list makes of the
// section's title.
//
// Risk: the title is read as it is shown, and the files come twice. Planted:
// planBlocks compares the masked title.
func TestTheFilesAreSaidOnceUnderAHiddenTitle(t *testing.T) {
	t.Parallel()
	h := &host{}
	run.Run(t.Context(), h, plan(&planned{plans: []model.Plan{saying("d", "what is written where", "replace a.yaml")}}, func(p *run.Plan) {
		p.Mask = func(s string) string { return strings.ReplaceAll(s, "written", "<name>") }
	}))
	if got, want := h.drawn(), []string{"what is <name> where", "  replace a.yaml"}; !slices.Equal(got, want) {
		t.Errorf("drawn %q, want %q", got, want)
	}
}

// TestAPlanNamesEachHistoryItWrites: a yes recorded in two projects is shown
// with both files, the plan's own last.
func TestAPlanNamesEachHistoryItWrites(t *testing.T) {
	t.Parallel()
	p := saying("d", "what changes", "one rule")
	p.Files = []model.Target{{Path: "a.yaml"}}
	p.Further = []model.Target{{Path: "x/history.jsonl", Append: true}}
	p.Record = &model.Target{Path: "history.jsonl", Append: true}
	h := &host{}
	run.Run(t.Context(), h, plan(&planned{plans: []model.Plan{p}}, nil))
	got := strings.Join(h.drawn(), "\n")
	at := -1
	for _, want := range []string{"make a.yaml", "append to x/history.jsonl", "append to history.jsonl"} {
		i := strings.Index(got, want)
		if i <= at {
			t.Fatalf("the plan is drawn as\n%s\nwant %q after the file before it", got, want)
		}
		at = i
	}
}

// TestAYesAppliesTheTruePlan: with a list that hides a path the apply is given
// the plan's own digest, and what it wrote is said masked.
//
// Risk: the masked copy is what is applied. Planted: the wrote and removed
// rows without the mask.
func TestAYesAppliesTheTruePlan(t *testing.T) {
	t.Parallel()
	p := saying("d", "what changes", "one rule")
	p.Files = []model.Target{{Path: listed + "/a.yaml"}, {Path: listed + "/b.yaml", Before: "x", Delete: true}}
	ch, h := &planned{plans: []model.Plan{p}}, &host{answers: []string{"y"}}
	run.Run(t.Context(), h, plan(ch, func(p *run.Plan) { p.Ask, p.Mask = true, whole }))
	if ch.applied != 1 || !slices.Equal(ch.agreed, []model.Digest{"d"}) {
		t.Errorf("applied %d times, agreed %q", ch.applied, ch.agreed)
	}
	if want := []string{"wrote <name>/a.yaml", "removed <name>/b.yaml"}; !slices.Equal(h.changes, want) || h.ended.What != "1 file written, 1 removed, run r1" {
		t.Errorf("changes %q, want %q; ended %+v", h.changes, want, h.ended)
	}
}

// TestAHiddenNameIsNotAskedFor: where the list changes the name a person would
// type, nothing is asked. The sentences of --confirm hide the name and what
// was given, and the name that is compared is the true one.
//
// Risk: a question that says the name, or an answer held to its masked form.
// Planted: the name asked for whatever the mask changed; the sentences without
// the mask; the comparison on masked words.
func TestAHiddenNameIsNotAskedFor(t *testing.T) {
	t.Parallel()
	of := func(mod func(*run.Plan)) (*planned, *host) {
		ch, h := &planned{plans: []model.Plan{saying("d", "what changes", "one rule")}}, &host{answers: []string{"y", listed}}
		run.Run(t.Context(), h, plan(ch, func(p *run.Plan) {
			p.Name, p.What, p.Mask = listed, "release", whole
			mod(p)
		}))
		return ch, h
	}
	ch, h := of(func(p *run.Plan) { p.Ask = true })
	if len(h.asked) != 0 || ch.applied != 0 || len(h.said) == 0 || h.ended.Word != model.Declined ||
		h.ended.What != "nothing was asked and nothing was changed: the release to type can't be shown under the names list" {
		t.Errorf("at a terminal: asked %q, applied %d times, ended %+v", h.asked, ch.applied, h.ended)
	}
	for given, says := range map[string]string{
		nothingGiven:   "this cannot be taken back, and --confirm did not name the release <name>: nothing was changed",
		"<name>":       "this cannot be taken back, and --confirm named <name>, not the release <name>: nothing was changed",
		listed + ".1":  "this cannot be taken back, and --confirm named <name>, not the release <name>: nothing was changed",
		"another name": "this cannot be taken back, and --confirm named another name, not the release <name>: nothing was changed",
	} {
		ch, h := of(func(p *run.Plan) { p.Applying, p.Confirmed = true, given })
		if ch.applied != 0 || h.ended.Word != model.Declined || h.ended.What != says {
			t.Errorf("--confirm %q: applied %d times, ended %+v, want %q", given, ch.applied, h.ended, says)
		}
	}
	if ch, h := of(func(p *run.Plan) { p.Applying, p.Confirmed = true, listed }); ch.applied != 1 || ch.confirmed != listed || h.ended.Word != model.Done {
		t.Errorf("--confirm with the name: applied %d times, confirmed %q, ended %+v", ch.applied, ch.confirmed, h.ended)
	}
}

// TestADeclinedRunGivesNoCommandThatHoldsAName: where the list changes the
// apply line, a declined run gives none and says so, in each of its forms.
//
// Risk: the line is said with the name, or with a hole a person would type.
// Planted: Next as it is; Next masked; Next alone asked, and not whether it is
// held.
func TestADeclinedRunGivesNoCommandThatHoldsAName(t *testing.T) {
	t.Parallel()
	const says = "; the command that applies it holds a name on the names list and is not given"
	for name, c := range map[string]struct {
		mod     func(*run.Plan)
		answers []string
		what    string
	}{
		"nobody to ask":              {func(*run.Plan) {}, nil, "nothing was changed"},
		"a name that quoting splits": {func(p *run.Plan) { p.Next, p.Held = "gragas test --reason 'zor'\\''blax' --apply", true }, nil, "nothing was changed"},
		"a no":                       {func(p *run.Plan) { p.Ask = true }, []string{"n"}, "nothing was changed"},
		"another name": {func(p *run.Plan) { p.Ask, p.Name, p.What = true, "1.0.0", "release" }, []string{"y", "1"},
			"the name typed was not 1.0.0 and nothing was changed"},
		"no --confirm": {func(p *run.Plan) { p.Applying, p.Name, p.What = true, "1.0.0", "release" }, nil,
			"this cannot be taken back, and --confirm did not name the release 1.0.0: nothing was changed"},
	} {
		ch, h := &planned{plans: []model.Plan{saying("d", "what changes", "one rule")}}, &host{answers: c.answers}
		run.Run(t.Context(), h, plan(ch, func(p *run.Plan) {
			p.Next, p.Mask = "gragas test --reason "+listed+" --apply", cut
			c.mod(p)
		}))
		if h.ended.Word != model.Declined || h.ended.Next != "" || h.ended.What != c.what+says {
			t.Errorf("%s: ended %+v, want %q and no next", name, h.ended, c.what+says)
		}
	}
}

// TestAnEndingHidesTheNamesItIsMadeOf: the tools no plugin writes a preset
// for, and what a run with nothing to do names, are masked on their own, so
// the sentence around them stands.
//
// Risk: one name takes the whole ending with it. Planted: either without the
// mask.
func TestAnEndingHidesTheNamesItIsMadeOf(t *testing.T) {
	t.Parallel()
	h := &host{}
	run.Run(t.Context(), h, plan(&toolsUnwritten{planned{plans: []model.Plan{saying("d", "what changes", "one rule")}}}, func(p *run.Plan) { p.Applying, p.Mask = true, whole }))
	if want := "1 file written, run r1; no installed plugin writes a preset for <name>, zorblint"; h.ended.What != want {
		t.Errorf("ended %+v, want %q", h.ended, want)
	}
	h = &host{}
	run.Run(t.Context(), h, plan(&namesOne{}, func(p *run.Plan) { p.Mask = whole }))
	if want := "nothing to do; <name>"; h.ended.What != want {
		t.Errorf("ended %+v, want %q", h.ended, want)
	}
}

type toolsUnwritten struct{ planned }

func (*toolsUnwritten) PresetsUnwritten() []string { return []string{listed, "zorblint"} }

type namesOne struct{ nothingLeft }

func (*namesOne) Unchanged() string { return listed + " is recorded already" }

// nothingGiven is --confirm left out.
const nothingGiven = ""
