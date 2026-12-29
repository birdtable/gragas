package format

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// plant is the stand-in name standInNames refuses, which no file of the
// fixture holds.
const plant = "alex"

// TestTheNamesCheckReadsEveryLineAndThePath plants the stand-in name in
// each kind of place a rulebook holds words: a rule's statement, a field the
// old check never read (the owner, a binding's remedy, a source's title, a
// decision's title), a row in braces, a comment and a file's path. Each is one
// names finding at its line, or at the file for a path, and no finding says
// the name. The clean control finds nothing, so the list is what finds each.
// That every file a rulebook is read from comes here is core/api's
// TestEveryFileATableRulebookIsReadFromIsHeldToTheNamesList.
// Planted failure: the check reads only the fields a reader picked out, or a
// finding quotes what it matched.
func TestTheNamesCheckReadsEveryLineAndThePath(t *testing.T) {
	t.Parallel()
	const rules = "language/go/rules/errors.jsonl"
	const clean = `{"slug":"go.errors.1","statement":"Wrap an error."}` + "\n"
	row := func(member string) string {
		return clean + `{"slug":"go.errors.2",` + member + `}` + "\n"
	}
	cases := []struct {
		name, file, data string
		line             int
	}{
		{"a statement", rules, row(`"statement":"Ask ` + plant + `, then wrap."`), 2},
		{"an owner", rules, row(`"owner":"` + plant + `"`), 2},
		{"a binding's remedy", "language/go/bindings.jsonl", row(`"remedy":"ask ` + plant + `"`), 2},
		{"a source's title", "sources.jsonl", row(`"title":"Effective Go by ` + plant + `"`), 2},
		{"a decision's title", "decisions.jsonl", row(`"title":"Wrap, as ` + plant + ` asked"`), 2},
		// A row is in braces, as a {slug} is: only a defined term's
		// reference is blanked, so a name inside one is read.
		{"an undefined reference", rules, row(`"statement":"Ask {` + plant + `}, then wrap."`), 2},
		{"a comment", "rulemap/other.yaml", "rows: []\n# kept by " + plant + "\n", 2},
		{"a path", "language/go/rules/" + plant + ".jsonl", clean, 0},
	}
	if got := NamesIn(standInNames(t), nil, rules, []byte(clean)); len(got) != 0 {
		t.Fatalf("the clean control: findings = %v", got)
	}
	for _, c := range cases {
		got := NamesIn(standInNames(t), nil, c.file, []byte(c.data))
		want := Finding{File: c.file, Line: c.line, Msg: NamesMsg, Fix: namesFix, Names: true}
		if c.line == 0 {
			want = Finding{File: c.file, Msg: NamesPathMsg, Fix: "rename the file, or the folder that holds it", Names: true}
		}
		if !slices.Equal(got, []Finding{want}) {
			t.Errorf("%s: findings = %v; want %v alone", c.name, got, want)
		}
		for _, f := range got {
			if strings.Contains(f.Msg+f.Fix, plant) {
				t.Errorf("%s: a finding says the name: %q", c.name, f.Msg+" "+f.Fix)
			}
		}
	}
}

// TestANameAValueHoldsAndNoLineDoesIsFound plants a two-word stand-in name
// where the load's value holds it and no one line does: folded over two lines
// of a statement and of a source's title, and in a quoted statement with an
// escape for its first letter. Each is one finding at the key's line, said in
// the value's words, for a list of the pattern and for one of the hash. The
// control, the name on one line, is the line's finding; a folded value whose
// one line holds the name is that line's finding alone, not two. Planted
// failure: the check reads lines only, as it once did, and the split and the
// escape pass.
func TestANameAValueHoldsAndNoLineDoesIsFound(t *testing.T) {
	t.Parallel()
	first, second := "quo"+"r", "ve"+"x" // the stand-in, built at run time
	lists := map[string]string{
		"a pattern": `\b` + first + `\s+` + second + `\b`,
		"a hash":    digest.Hex([]byte(first + " " + second)),
	}
	const file = "rulemap/other.yaml"
	const statement = "    statement: Wrap an error with what was being done."
	const title = "    title: Effective Go"
	const clean = "rows:\n  - left: go.errors.1\n" + statement + "\n  - left: go.errors.2\n" + title + "\n"
	cases := []struct {
		name, old, new string
		line           int
		msg            string
	}{
		{"the control: one line", statement, "    statement: Ask " + first + " " + second + ", then wrap an error.", 3, NamesMsg},
		{"a statement folded over two lines", statement, "    statement: >-\n      Ask " + first + "\n      " + second + ", then wrap an error.", 3, NamesValueMsg},
		{"a source's title folded over two lines", title, "    title: >-\n      Effective Go by " + first + "\n      " + second, 5, NamesValueMsg},
		{"a statement with an escape", statement, `    statement: "Ask \x` + "71" + first[1:] + " " + second + `, then wrap an error."`, 3, NamesValueMsg},
		{"a folded value whose one line holds it", statement, "    statement: >-\n      Wrap an error,\n      as " + first + " " + second + " asked.", 5, NamesMsg},
	}
	for listName, list := range lists {
		n, err := ParseNames([]byte(list + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := NamesIn(n, nil, file, []byte(clean)); len(got) != 0 {
			t.Fatalf("%s: the clean control: findings = %v", listName, got)
		}
		for _, c := range cases {
			data := strings.Replace(clean, c.old, c.new, 1)
			want := []Finding{{File: file, Line: c.line, Msg: c.msg, Fix: namesFix, Names: true}}
			if got := NamesIn(n, nil, file, []byte(data)); !slices.Equal(got, want) {
				t.Errorf("%s, %s: findings = %v; want %v alone", listName, c.name, got, want)
			}
		}
	}
}

// guideStatement is a line of guideText's one rule.
const guideStatement = "    statement: Return the error; do not log and return it."

// guideText is a guide of one fenced gragas block, with prose below it.
const guideText = "# Go\n\n## Errors\n\n```gragas\nrules:\n  - id: go.errors.1\n" + guideStatement + "\n```\n\n## Layout\n\nNo rules here.\n"

// TestANameAGuideBlockOrAHistoryLineHoldsInAValueIsFound plants the same
// two-word stand-in where a file that is not YAML is decoded: a fenced
// gragas block of a guide.md, decoded as YAML, and a line of history.jsonl,
// decoded as JSON. The name is written with an escape for its first letter,
// or folded over two lines of a statement, so no one line of the file holds
// it and the decoded value does: one finding at the key's line, said in the
// value's words. The controls, the name on one line, are the line's finding.
// A name in the prose below a block is the prose line's finding and does not
// hide a block's value above it. Planted failure: the check decodes by the
// extension, so a .md and a .jsonl file are read by lines only, and the
// escape and the fold pass, the two gaps of a scan that reads lines only.
func TestANameAGuideBlockOrAHistoryLineHoldsInAValueIsFound(t *testing.T) {
	t.Parallel()
	first, second := "quo"+"r", "ve"+"x" // the stand-in, built at run time
	n, err := ParseNames([]byte(`\b` + first + `\s+` + second + `\b` + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	bs := string(rune(92)) // a backslash, built at run time
	const guide = "language/go/guide.md"
	const statement = guideStatement
	const history = `{"number":1,"who":"team-a"}` + "\n" + `{"number":2,"who":"team-a"}` + "\n"
	const prose = "No rules here."
	cases := []struct {
		name, file string
		edit       func(string) string
		msgs       map[string]string // the line's text to find, by the message
	}{
		{"guide: the control, one line", guide, func(s string) string {
			return strings.Replace(s, statement, "    statement: Ask "+first+" "+second+", then return the error.", 1)
		}, map[string]string{"Ask " + first: NamesMsg}},
		{"guide: a statement with an escape", guide, func(s string) string {
			return strings.Replace(s, statement, `    statement: "Ask `+bs+`x71`+first[1:]+" "+second+`, then return the error."`, 1)
		}, map[string]string{"statement: \"Ask " + bs: NamesValueMsg}},
		{"guide: a statement folded over two lines", guide, func(s string) string {
			return strings.Replace(s, statement, "    statement: >-\n      Ask "+first+"\n      "+second+", then return the error.", 1)
		}, map[string]string{"statement: >-": NamesValueMsg}},
		{"guide: a value above a name in the prose below", guide, func(s string) string {
			s = strings.Replace(s, statement, `    statement: "Ask `+bs+`x71`+first[1:]+" "+second+`, then return the error."`, 1)
			return strings.Replace(s, prose, "Ask "+first+" "+second+" here.", 1)
		}, map[string]string{"statement: \"Ask " + bs: NamesValueMsg, "Ask " + first + " " + second + " here.": NamesMsg}},
		{"history: the control, one line", HistoryFile, func(s string) string {
			return strings.Replace(s, `"who":"team-a"`, `"who":"`+first+" "+second+`"`, 1)
		}, map[string]string{`"who":"` + first: NamesMsg}},
		{"history: a who with an escape", HistoryFile, func(s string) string {
			return strings.Replace(s, `"who":"team-a"`, `"who":"`+bs+`u0071`+first[1:]+" "+second+`"`, 1)
		}, map[string]string{`"who":"` + bs: NamesValueMsg}},
		{"history: an escape on the last line", HistoryFile, func(s string) string {
			i := strings.LastIndex(strings.TrimRight(s, "\n"), `"who":"`)
			j := i + len(`"who":"`)
			k := strings.Index(s[j:], `"`)
			return s[:j] + bs + `u0071` + first[1:] + " " + second + s[j+k:]
		}, map[string]string{`"who":"` + bs: NamesValueMsg}},
	}
	for file, data := range map[string]string{guide: guideText, HistoryFile: history} {
		if got := NamesIn(n, nil, file, []byte(data)); len(got) != 0 {
			t.Fatalf("the clean control: findings = %v", got)
		}
	}
	for _, c := range cases {
		clean := history
		if c.file == guide {
			clean = guideText
		}
		data := c.edit(clean)
		if data == clean {
			t.Fatalf("%s: the plant changed nothing in %s", c.name, c.file)
		}
		lines := strings.Split(data, "\n")
		var want []Finding
		for text, msg := range c.msgs {
			at := 0 // the last line that holds the text
			for i, l := range lines {
				if strings.Contains(l, text) {
					at = i + 1
				}
			}
			if at == 0 {
				t.Fatalf("%s: no line holds %q", c.name, text)
			}
			want = append(want, Finding{File: c.file, Line: at, Msg: msg, Fix: namesFix, Names: true})
		}
		slices.SortFunc(want, func(a, b Finding) int { return a.Line - b.Line })
		got := NamesIn(n, nil, c.file, []byte(data))
		if !slices.Equal(got, want) {
			t.Errorf("%s: findings = %v; want %v alone", c.name, got, want)
		}
	}
}

// TestAGuideBelowTheBooksBindingsIsReadAsAGuideToo: a layer may be named
// bindings, so <dir>/bindings/<part>/guide.md is a guide read block
// by block and, below the book's bindings/, a record it decodes whole. Both
// are read and the findings merge. Planted: a
// guide with an escaped name in a block, below the book's own bindings/, which
// the record read alone misses (it is no one YAML mapping); the same file in a
// folder merely named bindings, which only the guide read finds.
func TestAGuideBelowTheBooksBindingsIsReadAsAGuideToo(t *testing.T) {
	t.Parallel()
	first, second := "quo"+"r", "ve"+"x"
	n, err := ParseNames([]byte(`\b` + first + `\s+` + second + `\b` + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	bs := string(rune(92))
	text := strings.Replace(guideText, guideStatement,
		`    statement: "Ask `+bs+`x71`+first[1:]+" "+second+`, then return the error."`, 1)
	if text == guideText {
		t.Fatal("the plant changed nothing")
	}
	for _, c := range []struct{ name, bindings, file string }{
		{"a part of a layer named bindings", "bindings", "bindings/go/guide.md"},
		{"below the book's own bindings/ in a folder", "language/bindings", "language/bindings/go/guide.md"},
		{"in a folder merely named bindings", "bindings", "language/bindings/guide.md"},
	} {
		got := namesInBook(n, nil, c.bindings, c.file, []byte(text))
		if len(got) != 1 || got[0].Msg != NamesValueMsg {
			t.Errorf("%s: findings = %v; want its one value finding", c.name, got)
		}
	}
}

// TestATermsLiteralLineIsReadWithTheLiteralBlanked: the literal of a defined
// term passes on its own line in terms.jsonl and wherever else it is written
// bare, and a term reference in braces never reads as a name. Planted failure:
// the full-file read loses the term-literal allowance and the rulebook that
// defines a term for a name it must use goes red on the definition itself.
func TestATermsLiteralLineIsReadWithTheLiteralBlanked(t *testing.T) {
	t.Parallel()
	literals := Literals([]model.Term{{Slug: "person", Definition: "The stand-in.", Literal: plant}})
	for file, data := range map[string]string{
		"terms.jsonl":   `{"slug":"person","definition":"The stand-in.","literal":"` + plant + `"}` + "\n",
		"sources.jsonl": `{"slug":"go","title":"Effective Go by ` + plant + ` and {person}"}` + "\n",
	} {
		if got := NamesIn(standInNames(t), literals, file, []byte(data)); len(got) != 0 {
			t.Errorf("%s: findings = %v; want none, the literal is the rulebook's own", file, got)
		}
	}
}

// TestALoadWithNoListReadsNoFileForNames: with no list nothing is held, and
// NamesIn with a nil list finds nothing.
func TestALoadWithNoListReadsNoFileForNames(t *testing.T) {
	t.Parallel()
	if got := NamesIn(nil, nil, plant+".yaml", []byte(plant)); got != nil {
		t.Errorf("NamesIn(nil) = %v", got)
	}
}

// TestMaskHidesEveryNameAndTheWholeOfAHashedOne: a name the patterns find is
// cut wherever it stands; one found by its hash has no text to cut, so the
// whole string goes; no list and no name leave the string as it is.
func TestMaskHidesEveryNameAndTheWholeOfAHashedOne(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		names    *Names
		in, want string
	}{
		{standInNames(t), "rules/" + plant + "/x.yaml: by " + plant, "rules/" + MaskedName + "/x.yaml: by " + MaskedName},
		{standInNames(t), "rules/errors.yaml", "rules/errors.yaml"},
		{hashedNames(t), "rules/" + plant + ".yaml", MaskedName},
		{nil, plant, plant},
	} {
		if got := c.names.Mask(c.in); got != c.want {
			t.Errorf("Mask(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestABadPatternsErrorDoesNotQuoteThePattern: the line of the list that does
// not compile is named by its number, never by its text, which is a piece of
// the private list. Planted failure: the error carries the compiler's
// message, which quotes the pattern.
func TestABadPatternsErrorDoesNotQuoteThePattern(t *testing.T) {
	t.Parallel()
	_, err := ParseNames([]byte("fine\n(" + plant + "\n"))
	bad, ok := errors.AsType[*BadNames](err)
	if !ok || bad.Line != 2 || strings.Contains(err.Error(), plant) || err.Error() != "line 2 of the names file is not a pattern that compiles" {
		t.Errorf("err = %v; want line 2 and no pattern", err)
	}
}
