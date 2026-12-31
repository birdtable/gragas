package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckShowsThePinsChange: check's list gives a changed rule a difference
// with the value, the place and the reason, the document leaves it out, and a
// must rule's line is said at every run. A listed name in a line is hidden.
// Planted failure: the list has no difference, the document holds a kind the
// contract has not, the run says nothing of the must rule, or prints the name.
func TestCheckShowsThePinsChange(t *testing.T) {
	t.Parallel()
	bundle := oneStandinRule(t)
	got, _, err := placedProject{
		own: "d on\n", have: "d on\n", names: "quuxname\n",
		changes: `{"rule":"go.errors.1","tool":"standin","key":"b","value":{"max":5},"reason":"for quuxname"}`,
		bundle: func(book string) string {
			return strings.Replace(bundle(book), `"key": "a", "target": "source"`, `"key": "b", "options": {"max": 3}, "target": "source"`, 1)
		},
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf("d on\n"), nil }
			return p
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, r := range got.Listed {
		for _, d := range r.Differences {
			said = append(said, string(r.Rule)+" "+string(d.Kind)+": "+d.ChangeSaid())
		}
	}
	if len(said) != 1 || !strings.HasPrefix(said[0], `go.errors.1 changed: changed standin b to {"max":5} in . because for `) {
		t.Errorf("the list says %q", said)
	}
	run := strings.Join(got.Exempt, "\n")
	if !strings.Contains(run, `change of go.errors.1: changed standin b to {"max":5} in . because for `) {
		t.Errorf("the run says %q", run)
	}
	doc, err := contract.EncodeRules(got.PinRulebook, got.PinVersion, got.ListedSince, got.Listed)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(doc), `"kind": "changed"`) || !strings.Contains(string(doc), `"value": "standin b to {\"max\":5}"`) {
		t.Errorf("the document lacks the change:\n%s", doc)
	}
	if all := run + strings.Join(said, "\n"); strings.Contains(all, "quuxname") {
		t.Errorf("a listed name is printed:\n%s", all)
	}
}

// TestCheckFindsExamplesThatCannotStand: a line whose example files cannot
// stand in place of the release's is a finding at its line, which hides a
// listed name. Planted failure: the run finds nothing, or prints the name.
func TestCheckFindsExamplesThatCannotStand(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{
		own: "d on\n", have: "d on\n", names: "quuxname\n",
		changes: `{"rule":"go.errors.1","examples":{"good":"quuxname/good.go","bad":"quuxname/bad.go"},"reason":"r"}`,
		bundle:  oneStandinRule(t),
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf("d on\n"), nil }
			return p
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, f := range got.Findings {
		if f.Entity == "change of go.errors.1" && f.Line > 0 {
			said = append(said, f.Msg)
		}
	}
	if len(said) != 1 || !strings.Contains(said[0], "the release's examples hold until it is mended") || strings.Contains(said[0], "quuxname") {
		t.Errorf("the run finds %q", said)
	}
}

// TestCheckFindsAWasWordsWrittenByHand: a was_words the release does not say
// is a finding at its line. Planted failure: it is believed.
func TestCheckFindsAWasWordsWrittenByHand(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{
		own: "d on\n", have: "d on\n",
		changes: `{"rule":"go.errors.1","sentence":"Keep the errors.","was_words":{"sentence":"Keep nothing."},"reason":"r"}`,
		bundle:  oneStandinRule(t),
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf("d on\n"), nil }
			return p
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, f := range got.Findings {
		if f.Entity == "change of go.errors.1" && f.Line > 0 {
			said = append(said, f.Msg)
		}
	}
	if len(said) != 1 || !strings.Contains(said[0], "was_words is gragas's to write") {
		t.Errorf("the run finds %q", said)
	}
}

// TestAPlanOfAChangedPinSaysTheChange: the plan of a pin that gained a line
// of change says it as put in, not as a skip.
// Planted failure: the plan says nothing of it, or calls it a skip.
func TestAPlanOfAChangedPinSaysTheChange(t *testing.T) {
	t.Parallel()
	pin := stdPin("1.0.0", "")
	changed := strings.TrimSuffix(pin, "\n}\n") + ",\n  \"change\": [{\"rule\": \"std.errors.1\", \"value\": false, \"reason\": \"r\"}]\n}\n"
	u := planned120(t, pin, changed)
	_, out := shownPlan(t, upWorld(t, u), u, "")
	said := answerSaid(t, out.Plan)
	const line = "changed golangci-lint wrapcheck to false in . because r"
	if !strings.Contains(said, line+": put in") || strings.Contains(said, "skip of std.errors.1") {
		t.Errorf("the plan says: %s", said)
	}
}

// TestAPlanOfNewExamplesEndsOnVerify: the plan of a pin that gained examples
// ends on the command that proves them. Planted failure: they are taken for
// proven.
func TestAPlanOfNewExamplesEndsOnVerify(t *testing.T) {
	t.Parallel()
	pin := stdPin("1.0.0", "")
	changed := strings.TrimSuffix(pin, "\n}\n") + ",\n  \"change\": [{\"rule\": \"std.errors.1\", \"examples\": {\"good\": \"ex/good.go\", \"bad\": \"ex/bad.go\"}, \"reason\": \"r\"}]\n}\n"
	u := planned120(t, pin, changed)
	_, out := shownPlan(t, upWorld(t, u), u, "")
	last := out.Plan.Sections[len(out.Plan.Sections)-1]
	if last.Title != "Not proven yet" || len(last.Lines) != 1 || !strings.Contains(last.Lines[0], "gragas verify proves this project's examples of std.errors.1") {
		t.Errorf("the plan ends on %+v", last)
	}
}

// TestTheTextForAgentsSaysTheChange: a rule file and the review
// file say the project's value beside the rule it is of, and beside no other.
// Planted failure: one of them says the rule alone.
func TestTheTextForAgentsSaysTheChange(t *testing.T) {
	t.Parallel()
	changed := coreapi.AgentSaid{Changed: map[string]string{"go.errors.1": "changed x to 5"}}
	harness := plugin.HarnessSpec{Folder: ".helper", Index: "RULES.md", FilePattern: &plugin.FilePattern{}}
	rules, err := coreapi.AgentRules(t.Context(), oneQuery{}, answered{}, harness, changed)
	if err != nil {
		t.Fatal(err)
	}
	review, err := coreapi.ReviewFile(t.Context(), reviewQuery{}, reviewed{}, func(model.RuleID, int) (*model.RulePair, error) { return nil, nil }, harness, changed)
	if err != nil {
		t.Fatal(err)
	}
	for name, files := range map[string][]model.AgentFile{"the rule files": rules, "the review file": {review}} {
		said := ""
		for _, f := range files {
			said += string(f.Text)
		}
		if n := strings.Count(said, "[this project: changed x to 5]"); n != 1 {
			t.Errorf("%s say it %d times: %s", name, n, said)
		}
	}
}

// TestExplainSaysTheChangeOfARule: explain of a rule says the value the pin's
// change gives it, where, and why.
// Planted failure: explain says the release's rule alone.
func TestExplainSaysTheChangeOfARule(t *testing.T) {
	t.Parallel()
	var id model.RuleID
	e := explainWorldOfBook(t, func(book *model.Book) {
		id = book.Rules[0].ID
		book.Rules[0].Bindings = []model.Binding{{Tool: "lint", Target: model.TargetSource, Key: "a", Value: true, Severity: model.SeverityError}}
	}, func(map[string]string) {})
	pin := strings.Replace(e.files[".gragas/pin.json"], `"tags":`, `"change": [{"rule": "`+string(id)+`", "value": false, "reason": "r"}], "tags":`, 1)
	if err := e.Ports().Writer.Replace(e.root, ".gragas/pin.json", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	e.files[".gragas/pin.json"] = pin
	got, err := e.explain(t, "", string(id))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{string(id) + " changed lint a to false in . because r"}; !slices.Equal(got.Changes, want) {
		t.Errorf("explain says the changes %q, want %q", got.Changes, want)
	}
}

// acrossTheCut is a reason whose listed name lies across the byte a long word
// of a line of change is cut at.
func acrossTheCut() string { return strings.Repeat("a", 196) + " zorbquux" }

// TestExplainHidesAListedNameAcrossTheCut: the names list is asked about a
// whole word of a line of change, before the word is cut.
// Planted failure: the word is cut first, and half the name is printed.
func TestExplainHidesAListedNameAcrossTheCut(t *testing.T) {
	t.Parallel()
	var id model.RuleID
	e := explainWorldOfBook(t, func(book *model.Book) {
		id = book.Rules[0].ID
		book.Rules[0].Bindings = []model.Binding{{Tool: "lint", Target: model.TargetSource, Key: "a", Value: true, Severity: model.SeverityError}}
	}, func(map[string]string) {})
	pin := strings.Replace(e.files[".gragas/pin.json"], `"tags":`, `"change": [{"rule": "`+string(id)+`", "value": false, "reason": "`+acrossTheCut()+`"}], "tags":`, 1)
	if err := e.Ports().Writer.Replace(e.root, ".gragas/pin.json", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	e.files[".gragas/pin.json"] = pin
	e.SeedOutside("/names", "zorbquux\n")
	e.ask.NamesFile = "/names"
	got, err := e.explain(t, "", string(id))
	if err != nil {
		t.Fatal(err)
	}
	said := strings.Join(got.Changes, "\n")
	if strings.Contains(said, "zor") || !strings.Contains(said, " changed lint a to false in . because ") {
		t.Errorf("explain says the changes %q", said)
	}
}

// TestAPlanHidesAListedNameOfAChange: the plan's screen masks each word of a
// line of change on its own and before it is cut, so no half of a listed name
// is shown and the rest of the line is read.
// Planted failure: the word is cut first, or the whole line is hidden.
func TestAPlanHidesAListedNameOfAChange(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		reason, list, to, line string
	}{
		"across the cut": {reason: acrossTheCut(), list: madeUpName + "\n"},
		// a hashed name hides all it is asked with: one word, not the line
		"a short word": {reason: "for " + madeUpName, list: madeUpHash()},
		// the line stands, and is said beside the rule that moves
		"beside a move": {reason: acrossTheCut(), list: madeUpName + "\n", to: "1.2.0", line: "change of std.errors.1, "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pin := stdPin("1.0.0", "")
			changed := strings.TrimSuffix(pin, "\n}\n") + ",\n  \"change\": [{\"rule\": \"std.errors.1\", \"value\": false, \"reason\": \"" + c.reason + "\"}]\n}\n"
			before := pin
			if c.to != "" {
				before = changed
			}
			u := underList(planned120(t, before, changed), c.list)
			_, out := shownPlan(t, upWorld(t, u), u, c.to)
			var shown []string
			for _, s := range out.Plan.Sections {
				if s.Shown == nil {
					t.Fatalf("the section %q has no shown form", s.Title)
				}
				shown = append(shown, s.Shown.Lines...)
			}
			said := strings.Join(shown, "\n")
			if strings.Contains(said, "zor") || !strings.Contains(said, c.line+"changed golangci-lint wrapcheck to false in . because ") {
				t.Errorf("the plan shows: %s", said)
			}
		})
	}
}

// TestAReviewFileSaysTheProjectsSentence: the entry of a rule the project words
// holds that sentence, marked as the project's, and no other entry does.
// Planted failure: a reviewer is asked the rule without the project's words.
func TestAReviewFileSaysTheProjectsSentence(t *testing.T) {
	t.Parallel()
	said := coreapi.AgentSaid{Words: map[string]string{"go.errors.1": "Wrap it our way."}}
	harness := plugin.HarnessSpec{Folder: ".helper", Index: "REVIEW.md"}
	file, err := coreapi.ReviewFile(t.Context(), reviewQuery{}, reviewed{}, func(model.RuleID, int) (*model.RulePair, error) { return nil, nil }, harness, said)
	if err != nil {
		t.Fatal(err)
	}
	const line = "This project's words: Wrap it our way.\n"
	first, second, ok := strings.Cut(string(file.Text), "### go.errors.2")
	if !ok || !strings.Contains(first, "### go.errors.1\n\n"+line) || strings.Contains(second, line) {
		t.Errorf("the review file is:\n%s", file.Text)
	}
}
