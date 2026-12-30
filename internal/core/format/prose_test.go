package format

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// standInNames is a names list built at run time from a stand-in word
// (tests.doubles.7): no real forbidden name is in the repository.
func standInNames(t *testing.T) *Names {
	t.Helper()
	n, err := ParseNames([]byte("# made at run time\n\\balex\\b\n"))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// checkedRules and checkedTerms are where the checked book's rows stand.
const (
	checkedRules = "language/go/rules/errors.jsonl"
	checkedTerms = "terms.jsonl"
)

// gateTerm is a term whose literal a statement may write out.
func gateTerm() model.Term {
	return model.Term{Slug: "gate", Definition: "The check run before a push.", Literal: "make check"}
}

// checkedBook checks the book l as a command checks one read from tables:
// CheckTables with a site for each rule, a line each of checkedRules, and, with a
// names list, the names check over the rows of the rules and of the terms.
func checkedBook(t *testing.T, book model.Book, names *Names) Loaded {
	t.Helper()
	p, root := seeded(t, map[string]string{})
	l := Loaded{Book: book}
	sites := map[string]Site{}
	for i, r := range book.Rules {
		sites["rule:"+string(r.ID)] = Site{File: checkedRules, Line: i + 1}
	}
	if err := CheckTables(p.Tree, root, &l, sites); err != nil {
		t.Fatal(err)
	}
	literals := Literals(book.Terms)
	l.Findings = append(l.Findings, NamesIn(names, literals, checkedRules, rowsOf(t, book.Rules))...)
	l.Findings = append(l.Findings, NamesIn(names, literals, checkedTerms, rowsOf(t, book.Terms))...)
	return l
}

// rowsOf is one JSON line for each of rows.
func rowsOf[T any](t *testing.T, rows []T) []byte {
	t.Helper()
	var out []byte
	for _, r := range rows {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		out = append(append(out, line...), '\n')
	}
	return out
}

// twoRules is a book of go.errors.1 with the statement and origin given, of a
// second rule with no fault, and of the terms, under the word budget.
func twoRules(statement string, origin model.Origin, budget int, terms ...model.Term) model.Book {
	return model.Book{
		Identity: model.RulebookIdentity{Budgets: &model.Budgets{StatementWords: budget}},
		Terms:    append([]model.Term{gateTerm()}, terms...),
		Rules: []model.Rule{
			{ID: "go.errors.1", Statement: statement, Origin: origin},
			{ID: "go.layout.1", Statement: "Keep a folder to one subject.", Origin: model.Authored},
		},
	}
}

func TestThePlantedProseViolationsAreEachOneFindingWithALine(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, statement, want string }{
		{"clean control", "Wrap an error with what was being done.", ""},
		{"a term with a literal passes", "Run {gate} before a push, and call make check by name.", ""},
		{"two sentences", "Wrap the error. Return it after.", "the statement is 2 sentences"},
		{"passive", "Make sure each error is wrapped with context.", "the statement is passive"},
		{"not the imperative", "Every error wraps its cause.", "which is not the imperative"},
		{"a description", "Returns the error with context.", "which is not the imperative"},
		{"we", "Wrap the error so we can find it.", "says we or our"},
		{"a bare tool name outside the rulebook's terms", "Ask alex before you wrap an error.", NamesMsg},
		{"an undefined term", "Run {lint} before a push.", "the term {lint} is not defined"},
		{"over the budget", "Wrap the error with what was being done and say which step of the work failed.", "the statement is 16 words and the budget is 12"},
	}
	var listing strings.Builder
	ran := 0
	for _, c := range cases {
		got := checkedBook(t, twoRules(c.statement, model.Authored, 12), standInNames(t))
		ran++
		listing.WriteString("## " + c.name + "\n")
		for _, f := range got.Findings {
			listing.WriteString(f.String() + "\n")
		}
		if c.want == "" {
			if len(got.Findings) != 0 {
				t.Errorf("%s: findings = %v", c.name, got.Findings)
			}
			continue
		}
		if len(got.Findings) != 1 || got.Findings[0].Line != 1 || !strings.Contains(got.Findings[0].Msg, c.want) || got.Findings[0].Fix == "" {
			t.Errorf("%s: findings = %v; want one at line 1 holding %q with a fix", c.name, got.Findings, c.want)
		}
	}
	if ran != len(cases) {
		t.Fatalf("ran %d of %d", ran, len(cases))
	}
	configtest.Golden(t, "prose.golden", []byte(listing.String()))
}

func TestAPatternThatDoesNotCompileIsABadNamesErrorAtItsLine(t *testing.T) {
	t.Parallel()
	_, err := ParseNames([]byte("fine\n\n(unclosed\n"))
	bad, ok := errors.AsType[*BadNames](err)
	if !ok || bad.Line != 3 {
		t.Fatalf("err = %v; want *BadNames at line 3", err)
	}
}

func TestTheNamesCheckReadsTheReasoningToo(t *testing.T) {
	t.Parallel()
	book := twoRules("Wrap an error with what was being done.", model.Authored, 30)
	book.Rules[0].Reasoning = &model.Reasoning{Definition: "alex asked for it."}
	got := checkedBook(t, book, standInNames(t))
	if len(got.Findings) != 1 || got.Findings[0].Msg != NamesMsg || got.Findings[0].Line != 1 {
		t.Fatalf("findings = %v", got.Findings)
	}
}

func FuzzParseNames(f *testing.F) {
	for _, s := range []struct{ file, text string }{
		{"# made-up names\n\nacme\n\\bwidgetco\\b\n", "made by Acme"},
		{"(unclosed\n", "anything"},
		{"\n\n# only comments\n", "acme"},
		{"a{2,3}\n\x00\n", "aaaa"},
		{"4135aa9dc1b842a653dea846903ddb95bfb8c5a10c504a7fa16e10bc31d1fdf0\n", "Alex was here"},
	} {
		f.Add([]byte(s.file), s.text)
	}
	f.Fuzz(func(t *testing.T, file []byte, text string) {
		n, err := ParseNames(file)
		if err != nil {
			if _, ok := errors.AsType[*BadNames](err); !ok {
				t.Fatalf("err = %T; want *BadNames", err)
			}
			return
		}
		if m := n.Find(text); m != "" && m != MaskedName && !strings.Contains(strings.ToLower(text), strings.ToLower(m)) {
			t.Fatalf("Find(%q) = %q, which is not in the text", text, m)
		}
	})
}

func FuzzLintStatement(f *testing.F) {
	for _, s := range []string{"Wrap the error.", "Errors must be wrapped. We do.", "{x} and {", "", "...", "`code` runs"} {
		f.Add(s, 5)
	}
	f.Fuzz(func(t *testing.T, text string, budget int) {
		for _, i := range lintStatement(text, budget) {
			if i.msg == "" || i.fix == "" {
				t.Fatalf("an issue with no message or no fix for %q", text)
			}
		}
		_ = undefinedTerms(text, map[string]bool{})
	})
}

// TestATermWhoseLiteralIsTheNameLetsTheBareNamePass plants the stand-in name
// as the literal of a term: the same text is one finding when the term is not
// defined and none when it is, so the allowance is what lets it pass. A literal
// inside a longer word hides nothing.
func TestATermWhoseLiteralIsTheNameLetsTheBareNamePass(t *testing.T) {
	t.Parallel()
	const text = "Ask alex before you wrap an error."
	check := func(terms ...model.Term) []Finding {
		return checkedBook(t, twoRules(text, model.Authored, 12, terms...), standInNames(t)).Findings
	}
	if got := check(); len(got) != 1 {
		t.Fatalf("without the term: findings = %v, want one", got)
	}
	if got := check(model.Term{Slug: "person", Definition: "The stand-in.", Literal: "alex"}); len(got) != 0 {
		t.Errorf("with the term: findings = %v, want none", got)
	}
	if got := check(model.Term{Slug: "part", Definition: "A piece.", Literal: "le"}); len(got) != 1 {
		t.Errorf("a literal inside a longer word: findings = %v, want one", got)
	}
}

// TestARetiredTermAllowsNeitherItsSlugNorItsLiteral: the same text that the
// defined term lets pass is three findings when the term is retired, the bare
// name the names list refuses, the term in braces that no longer defines
// anything, and the term's own literal in its row of terms.jsonl, which the
// names check reads like every line and nothing allows once the term is
// retired. The names list is the stand-in made in the test.
// Planted failure: a retired term still feeds the names check or the lint.
func TestARetiredTermAllowsNeitherItsSlugNorItsLiteral(t *testing.T) {
	t.Parallel()
	const text = "Ask alex and {person} before you wrap an error."
	person := model.Term{Slug: "person", Definition: "The stand-in.", Literal: "alex"}
	check := func() []Finding {
		return checkedBook(t, twoRules(text, model.Authored, 12, person), standInNames(t)).Findings
	}
	if got := check(); len(got) != 0 {
		t.Fatalf("with the term defined: findings = %v, want none", got)
	}
	person.Status = model.Retired
	got := check()
	var names []string
	for _, f := range got {
		if f.Msg == NamesMsg {
			names = append(names, fmt.Sprintf("%s:%d", f.File, f.Line))
		}
	}
	if len(got) != 3 || !slices.Equal(names, []string{checkedRules + ":1", checkedTerms + ":2"}) {
		t.Errorf("with the term retired: findings = %v, want three, the names ones at the statement and the literal", got)
	}
}
