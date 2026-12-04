package release_test

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// mapRule is a rule id with status s, replaced by by when by is not "".
func mapRule(id string, s model.Status, by string) model.Rule {
	return model.Rule{ID: model.RuleID(id), Status: s, ReplacedBy: model.RuleID(by)}
}

func mapBook(name string, rules ...model.Rule) model.Book {
	return model.Book{Identity: model.RulebookIdentity{Name: name}, Rules: rules}
}

func row(left, arrived string, m model.MapMark, reason string) model.RuleMapRow {
	return model.RuleMapRow{Left: model.RuleID(left), Arrived: model.RuleID(arrived), Mark: m, Reason: reason}
}

// computes is a Compare that marks every pair mark, or cannot compare when
// mark is "".
func computes(mark model.MapMark) release.Compare {
	return func(model.Rule, model.Rule) (model.MapMark, bool) { return mark, mark != "" }
}

// TestRuleMapOfTakesTheComputedMarkAndTheDeclaredOneOnlyWhereItCannotCompare:
// a mark link can compute replaces the author's, one it cannot is the
// author's and says so, and a row to nothing is never compared. Risk: a
// declaration that calls a weaker rule the same and is published as computed.
func TestRuleMapOfTakesTheComputedMarkAndTheDeclaredOneOnlyWhereItCannotCompare(t *testing.T) {
	t.Parallel()
	here := mapBook("a", mapRule("go.x.1", model.Active, ""), mapRule("go.x.2", model.Active, ""))
	there := mapBook("b", mapRule("go.y.1", model.Active, ""))
	decl := model.RuleMapDecl{Toward: "b", Rows: []model.RuleMapRow{row("go.x.1", "go.y.1", model.MapSame, "why"), row("go.x.2", "", model.MapNone, "gone")}}
	got, findings, err := release.RuleMapOf(here, decl, there, computes(model.MapWeaker))
	if err != nil || len(findings) != 0 {
		t.Fatalf("RuleMapOf: %v, %v", findings, err)
	}
	want := []release.MapRow{{Left: "go.x.1", Arrived: "go.y.1", Mark: model.MapWeaker, Reason: "why"}, {Left: "go.x.2", Mark: model.MapNone, Reason: "gone"}}
	if !slices.Equal(got.Rows, want) {
		t.Errorf("computed: rows %+v, want %+v", got.Rows, want)
	}
	got, _, _ = release.RuleMapOf(here, decl, there, computes(""))
	if r := got.Rows[0]; r.Mark != model.MapSame || !r.Declared {
		t.Errorf("not comparable: row %+v, want the declared same, marked declared", r)
	}
	if r := got.Rows[1]; r.Declared {
		t.Errorf("a row to nothing is marked declared: %+v", r)
	}
	if _, _, err := release.RuleMapOf(here, decl, mapBook("c"), computes("")); !errors.Is(err, release.ErrMapToward) {
		t.Errorf("a map given the wrong rulebook: %v, want ErrMapToward", err)
	}
}

// TestARowToARetiredOrMissingRuleIsAFinding: done-when of M5-05. A row whose
// rule arrived at is retired or absent, or whose rule left is retired with
// nothing to replace it or absent, is a finding; the row is still published,
// with the declared mark. Risk: a switch that lands a project on a rule the
// other rulebook has retired.
func TestARowToARetiredOrMissingRuleIsAFinding(t *testing.T) {
	t.Parallel()
	here := mapBook("a", mapRule("go.x.1", model.Active, ""), mapRule("go.x.2", model.Active, ""), mapRule("go.x.3", model.Retired, ""), mapRule("go.x.4", model.Active, ""))
	there := mapBook("b", mapRule("go.y.1", model.Retired, ""), mapRule("go.y.2", model.Active, ""))
	decl := model.RuleMapDecl{Toward: "b", Rows: []model.RuleMapRow{
		row("go.x.1", "go.y.1", model.MapSame, "r"),
		row("go.x.2", "go.y.9", model.MapSame, "r"),
		row("go.x.3", "go.y.2", model.MapSame, "r"),
		row("go.x.4", "go.y.2", model.MapTighter, "r"),
		row("go.x.9", "", model.MapNone, "r"),
	}}
	got, findings, err := release.RuleMapOf(here, decl, there, computes(model.MapSame))
	if err != nil {
		t.Fatal(err)
	}
	var lefts []model.RuleID
	for _, f := range findings {
		lefts = append(lefts, f.Left)
	}
	if want := []model.RuleID{"go.x.1", "go.x.2", "go.x.3", "go.x.9"}; !slices.Equal(lefts, want) {
		t.Errorf("findings on %v, want %v: %+v", lefts, want, findings)
	}
	if !strings.Contains(findings[0].Message, "retired in b") {
		t.Errorf("the retired arrival's finding says %q", findings[0].Message)
	}
	if r := got.Rows[0]; r.Mark != model.MapSame || !r.Declared {
		t.Errorf("a row to a retired rule: %+v, want its declared mark, marked declared", r)
	}
	if r := got.Rows[3]; r.Mark != model.MapSame || r.Declared {
		t.Errorf("a sound row: %+v, want the computed same", r)
	}
}

// TestARetiredRuleTakesTheRowItsReplacedByChainReaches: a retired rule with
// no row of its own and a replaced_by follows the chain to the first rule
// with a row, and with none is mapped to nothing; a cycle ends. Risk: a
// project on an old rule that the map says nothing about.
func TestARetiredRuleTakesTheRowItsReplacedByChainReaches(t *testing.T) {
	t.Parallel()
	here := mapBook("a",
		mapRule("go.x.1", model.Active, ""),
		mapRule("go.x.2", model.Retired, "go.x.3"),
		mapRule("go.x.3", model.Retired, "go.x.1"),
		mapRule("go.x.4", model.Retired, "go.x.5"),
		mapRule("go.x.5", model.Retired, "go.x.4"),
	)
	there := mapBook("b", mapRule("go.y.1", model.Active, ""))
	decl := model.RuleMapDecl{Toward: "b", Rows: []model.RuleMapRow{row("go.x.1", "go.y.1", model.MapTighter, "r")}}
	got, findings, err := release.RuleMapOf(here, decl, there, computes(""))
	if err != nil || len(findings) != 0 {
		t.Fatalf("RuleMapOf: %v, %v", findings, err)
	}
	want := []release.MapRow{
		{Left: "go.x.1", Arrived: "go.y.1", Mark: model.MapTighter, Reason: "r", Declared: true},
		{Left: "go.x.2", Arrived: "go.y.1", Mark: model.MapTighter, Reason: "replaced by go.x.3", Declared: true},
		{Left: "go.x.3", Arrived: "go.y.1", Mark: model.MapTighter, Reason: "replaced by go.x.1", Declared: true},
		{Left: "go.x.4", Mark: model.MapNone, Reason: "replaced by go.x.5"},
		{Left: "go.x.5", Mark: model.MapNone, Reason: "replaced by go.x.4"},
	}
	if !slices.Equal(got.Rows, want) {
		t.Errorf("rows\n%+v\nwant\n%+v", got.Rows, want)
	}
}

// TestTheMapIsTheSameBytesWhateverTheOrderOfItsInputs: done-when of M5-05,
// the map is deterministic and canonical. For generated books and
// declarations, shuffling the rules and the declared rows changes no byte of
// the file, the rows are in id order with no left twice, and the file opens
// with its format version. Risk: a release whose map differs between two
// builds of one commit, so its digest does not reproduce.
func TestTheMapIsTheSameBytesWhateverTheOrderOfItsInputs(t *testing.T) {
	t.Parallel()
	seed := uint64(0x2545f4914f6cdd1d)
	n := func(k int) int {
		seed ^= seed << 13
		seed ^= seed >> 7
		seed ^= seed << 17
		return int(seed % uint64(k))
	}
	marks := model.MapMarks()
	statuses := []model.Status{model.Active, model.Retired, model.Proposed}
	ids := func(p string, k int) []string {
		out := make([]string, k)
		for i := range out {
			out[i] = "go." + p + "." + string(rune('1'+i))
		}
		return out
	}
	for c := range 300 {
		left, right := ids("x", 1+n(8)), ids("y", 1+n(5))
		here, there := mapBook("a"), mapBook("b")
		for _, id := range left {
			by := ""
			if n(3) == 0 {
				by = left[n(len(left))]
			}
			here.Rules = append(here.Rules, mapRule(id, statuses[n(3)], by))
		}
		for _, id := range right {
			there.Rules = append(there.Rules, mapRule(id, statuses[n(3)], ""))
		}
		decl := model.RuleMapDecl{Toward: "b"}
		for _, id := range left {
			if n(2) == 0 {
				m := marks[n(len(marks))]
				arrived := ""
				if m != model.MapNone {
					arrived = right[n(len(right))]
				}
				decl.Rows = append(decl.Rows, row(id, arrived, m, "why "+id))
			}
		}
		compare := func(l, a model.Rule) (model.MapMark, bool) {
			if len(l.ID)%2 == 0 {
				return "", false
			}
			return marks[(len(l.ID)+len(a.ID))%3], true
		}
		first, findings, err := release.RuleMapOf(here, decl, there, compare)
		if err != nil {
			t.Fatalf("case %d: %v", c, err)
		}
		b1, err := first.Encode()
		if err != nil {
			t.Fatalf("case %d: Encode: %v", c, err)
		}
		shuffle := func(k int, swap func(i, j int)) {
			for i := k - 1; i > 0; i-- {
				swap(i, n(i+1))
			}
		}
		shuffle(len(here.Rules), func(i, j int) { here.Rules[i], here.Rules[j] = here.Rules[j], here.Rules[i] })
		shuffle(len(decl.Rows), func(i, j int) { decl.Rows[i], decl.Rows[j] = decl.Rows[j], decl.Rows[i] })
		second, again, err := release.RuleMapOf(here, decl, there, compare)
		if err != nil {
			t.Fatalf("case %d: %v", c, err)
		}
		b2, _ := second.Encode()
		if !bytes.Equal(b1, b2) || !slices.Equal(findings, again) {
			t.Fatalf("case %d: shuffled inputs gave\n%s\nand\n%s", c, b1, b2)
		}
		if !slices.IsSortedFunc(first.Rows, func(a, b release.MapRow) int { return strings.Compare(string(a.Left), string(b.Left)) }) {
			t.Fatalf("case %d: rows out of order: %+v", c, first.Rows)
		}
		if !bytes.HasPrefix(b1, []byte("{\n  \"format\": 1,\n")) {
			t.Fatalf("case %d: the file does not open with its version:\n%s", c, b1)
		}
	}
}

// displayOnly are the fields of a rule map that say why and decide nothing.
func displayOnly() []string { return []string{"Reason", "Message"} }

// mapReads is each place src reads a display-only field in a condition, a
// comparison or a switch.
func mapReads(t *testing.T, name, src string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var hits []string
	look := func(e ast.Node) {
		if e == nil {
			return
		}
		ast.Inspect(e, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok && slices.Contains(displayOnly(), s.Sel.Name) {
				hits = append(hits, name+": ."+s.Sel.Name)
			}
			return true
		})
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfStmt:
			look(x.Cond)
		case *ast.SwitchStmt:
			look(x.Tag)
		case *ast.CaseClause:
			for _, e := range x.List {
				look(e)
			}
		case *ast.ForStmt:
			look(x.Cond)
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ || x.Op == token.LAND || x.Op == token.LOR {
				look(x)
			}
		case *ast.IndexExpr:
			look(x.Index)
		}
		return true
	})
	return hits
}

// TestTheMapDecidesNothingOnAReason: arch.ports.19. A row's reason and a
// finding's message are written by a person and decide nothing. Planted: a
// condition on the reason is found; the control, one on the mark, is not.
func TestTheMapDecidesNothingOnAReason(t *testing.T) {
	t.Parallel()
	if got := mapReads(t, "planted.go", "package p\nfunc f(r R) bool { if r.Reason == \"same\" { return true }; return false }"); len(got) == 0 {
		t.Fatal("a planted read of the reason was not found")
	}
	if got := mapReads(t, "control.go", "package p\nfunc f(r R) bool { if r.Mark == \"same\" { return true }; return false }"); len(got) != 0 {
		t.Fatalf("control found %v", got)
	}
	src, err := os.ReadFile("rulemap.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := mapReads(t, "rulemap.go", string(src)); len(got) != 0 {
		t.Errorf("%v: the rule map decides on a field that is display only", got)
	}
}
