package check_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/cmd/check"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// helpList is the rows of the list of check's help that starts with the line
// head, each on one line.
func helpList(t *testing.T, head string) []string {
	t.Helper()
	_, after, ok := strings.Cut(check.New(newInBook()).Long, "\n"+head+"\n")
	if !ok {
		t.Fatalf("the help has no line %q", head)
	}
	var rows []string
	for line := range strings.Lines(after) {
		switch line = strings.TrimSuffix(line, "\n"); {
		case strings.HasPrefix(line, "- "):
			rows = append(rows, line[2:])
		case strings.HasPrefix(line, "  "):
			rows[len(rows)-1] += line[1:]
		default:
			return rows
		}
	}
	return rows
}

const (
	endsHead   = "Ends findings, exit 1 (* for a must rule in force):"
	listedHead = "Listed, ends 0 unless --fail-on names it:"
)

// TestTheHelpListsEachKindWhereACheckPutsIt: each kind of a project's finding
// stands once, with words, in the list the code puts it in, and the kinds only a
// must rule ends on are marked in the first and named in the second.
//
// Risk: the help says a kind fails and it passes, or a new kind that no one can
// name since the help doesn't have it. Planted: a kind with no words.
func TestTheHelpListsEachKindWhereACheckPutsIt(t *testing.T) {
	t.Parallel()
	ends, listed := helpList(t, endsHead), helpList(t, listedHead)
	soft := make([]string, 0, len(model.SoftenedKinds()))
	for _, k := range model.SoftenedKinds() {
		soft = append(soft, string(k))
	}
	want := []string{
		strings.Join(soft, ", ") + ": for a should or may rule or a rule on trial",
		"tool-config: for any rule, a weaker line .gragas/baseline.jsonl holds, which --fail-on does not end on",
		"wiring-missing: for a hook line, and where gragas reads no CI file",
		"no-build-installed, package-not-there: without --ci",
	}
	if len(listed) < len(want) || !slices.Equal(listed[:len(want)], want) {
		t.Fatalf("the second list starts %q, want %q", listed, want)
	}
	listed = listed[len(want):]
	for _, k := range model.ProjectKinds() {
		in, out, name := ends, listed, string(k)
		switch {
		case !model.GateFinding{Kind: k}.Fails():
			in, out = listed, ends
		case slices.Contains(model.SoftenedKinds(), k):
			name += " *"
		case k == model.GateNoBuildInstalled || k == model.GatePackageNotThere:
			name += " (with --ci)"
		}
		at := slices.IndexFunc(in, func(row string) bool { return strings.HasPrefix(row, name+": ") && len(row) > len(name)+2 })
		if at < 0 || slices.ContainsFunc(out, func(row string) bool { return strings.HasPrefix(row, string(k)) }) {
			t.Errorf("%s is not in its list alone, with words:\n%q\n%q", name, ends, listed)
		}
	}
	if n := len(ends) + len(listed); n != len(model.ProjectKinds()) {
		t.Errorf("the lists have %d rows for %d kinds", n, len(model.ProjectKinds()))
	}
}

// TestFailOnTakesOneKindAValue: the kinds reach the check once each. A word
// that is no kind, a comma list and an empty value end on usage before any
// check, with the kinds there are and nothing of what was typed.
//
// Risk: a misspelled kind that is passed over, so the run it was to stop
// passes, or a login typed there that the answer repeats.
func TestFailOnTakesOneKindAValue(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{})
	runCheck(t, s, "--fail-on", "archived", "--fail-on=counts", "--fail-on", "archived")
	if want := []model.GateKind{model.GateCounts, model.GateArchived}; !slices.Equal(*s.failOn, want) || s.ended.Word != model.Done {
		t.Errorf("the check was told %q and ended %q, want %q and done", *s.failOn, s.ended.Word, want)
	}
	for _, typed := range []string{"count", "counts,archived", "", " counts", "Counts", "https://user:hunter2@example.com"} {
		s := inProject(model.ProjectCheck{})
		runCheck(t, s, "--fail-on", "counts", "--fail-on", typed)
		what := s.ended.What
		if *s.projectAsked || s.ended.Word != model.Usage || !strings.Contains(what, "tool-config, ") || !strings.Contains(what, "release-not-held") {
			t.Errorf("--fail-on %q: asked %t, ended %+v; want usage before the check, with the kinds", typed, *s.projectAsked, s.ended)
		}
		if strings.Contains(what, "hunter2") || strings.Contains(what, "counts,") && !strings.Contains(what, "tracked-files, counts, withdrawn") {
			t.Errorf("--fail-on %q is repeated: %s", typed, what)
		}
	}
}

// TestNoValueOfFailOnLetsAKindOfTheSetPass: a finding of each kind that ends a
// check ends it whatever kinds the run names, and a check that is not ready
// stays so.
//
// Risk: the flag chooses what may pass, as it once did.
func TestNoValueOfFailOnLetsAKindOfTheSetPass(t *testing.T) {
	t.Parallel()
	all := make([]string, 0, 2*len(model.ProjectKinds()))
	for _, k := range model.ProjectKinds() {
		all = append(all, "--fail-on", string(k))
	}
	for _, k := range model.ProjectKinds() {
		f := model.GateFinding{Kind: k, Entity: "a", Msg: "b"}
		if !f.Fails() {
			continue
		}
		for _, args := range [][]string{nil, {"--fail-on", "counts"}, {"--fail-on", string(k)}, all} {
			s := inProject(model.ProjectCheck{Findings: []model.GateFinding{f}})
			if runCheck(t, s, args...); s.ended.Word != model.Findings {
				t.Errorf("%s with %q ended %q, want findings", k, args, s.ended.Word)
			}
		}
	}
	s := inProject(model.ProjectCheck{Findings: []model.GateFinding{{Kind: model.GateCounts, Asked: true}}, NotChecked: []model.NotChecked{{Tool: "lint", Bindings: 2, Msg: "not found"}}})
	if runCheck(t, s, all...); s.ended.Word != model.NotReady {
		t.Errorf("a check that could not ask a tool ended %q, want not ready", s.ended.Word)
	}
}

// TestAFindingTheRunNamedIsSaidAsOneThatEndsTheCheck: under the heading of
// those that end it, as fails in the document, as no notice in SARIF, and by a
// list whose line to the findings names the kind again.
//
// Risk: a run that ends findings and lists none that ends it, or a list that
// sends to a check that ends done.
func TestAFindingTheRunNamedIsSaidAsOneThatEndsTheCheck(t *testing.T) {
	t.Parallel()
	found := func(asked bool) inBook {
		return inProject(model.ProjectCheck{Findings: []model.GateFinding{{Kind: model.GateCounts, Entity: "a.go:3", Msg: "new", Asked: asked}}})
	}
	for _, asked := range []bool{false, true} {
		s := found(asked)
		runCheck(t, s)
		text := sprint(s.ended.Lead)
		if strings.Contains(text, "Findings that end the check") != asked || strings.Contains(text, "Listed only") == asked {
			t.Errorf("asked %t: the listing is %s", asked, text)
		}
		s = found(asked)
		s.json = true
		runCheck(t, s)
		if doc, ok := (*s.written).(coreapi.ProjectDoc); !ok || len(doc.Findings) != 1 || doc.Findings[0].Fails != asked {
			t.Errorf("asked %t: the document is %+v", asked, *s.written)
		}
		s = found(asked)
		s.sarif = true
		runCheck(t, s)
		result := `"ruleId":"` + model.ProjectCheckID(model.GateCounts) + `"`
		if doc := strings.Join(strings.Fields(string(*s.encoded)), ""); strings.Contains(doc, `"level":"note"`) == asked || !strings.Contains(doc, result) {
			t.Errorf("asked %t: the SARIF document is %s", asked, doc)
		}
	}
	s := found(true)
	runCheck(t, s, "--list", "--fail-on", "counts")
	if s.ended.Word != model.Findings || s.ended.Next != "gragas check --fail-on counts" {
		t.Errorf("the list ended %+v, want findings and the same kinds in its line", s.ended)
	}
}
