package release

import (
	"errors"
	"fmt"
	"github.com/birdtable/gragas/internal/ordered"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// RuleMapFormat is the version of release/rulemap/<name>.json, which the file
// carries in its format field (store.schemas.2). A reader takes this version
// and refuses another, naming both.
const RuleMapFormat = 1

// RuleMapDir is the folder of a release that holds its rule maps, one file
// per rulebook mapped toward, release/rulemap/<toward>.json.
const RuleMapDir = "rulemap"

// ReasonReplacedBy is the reason of a row a retired rule's replaced_by gives,
// followed by the id of the rule that replaced it.
const ReasonReplacedBy = "replaced by"

// Compare is what the bindings of the rule arrived at ask against those of the
// rule left, as link compares them; ok is false where they cannot be compared.
// coreapi builds it from link.MapMark and the plugin of each tool: release
// imports no context.
type Compare func(left, arrived model.Rule) (mark model.MapMark, ok bool)

// MapRow is one row of a published rule map.
type MapRow struct {
	// Left is the id of the rule of the rulebook released. Decides.
	Left model.RuleID
	// Arrived is the id of the rule of the rulebook mapped toward; "" when
	// the mark is none. Decides.
	Arrived model.RuleID
	// Mark is what the rule arrived at asks against the rule left. Decides.
	Mark model.MapMark
	// Reason is why: the author's words, or "replaced by" and an id. Display
	// only.
	Reason string
	// Declared is true when the mark is the author's, because the bindings
	// could not be compared. Decides: a switch shows such a mark as declared.
	Declared bool
}

// RuleMap is one rule map of a release: from the rulebook released toward one
// other, in that direction only (S28). Its rows are in the order of their
// left ids.
type RuleMap struct {
	// Rulebook is the name of the rulebook released. Decides.
	Rulebook string
	// Toward is the name of the rulebook mapped toward. Decides.
	Toward string
	// Rows are the rows, by left id. Decides.
	Rows []MapRow
}

// MapFinding is a fault of a rule map: a row whose rule left or arrived at
// will not hold.
type MapFinding struct {
	// Left is the row's rule left. Decides.
	Left model.RuleID
	// Message says what is wrong. Display only.
	Message string
}

// ErrMapToward is a declared map whose toward is not the rulebook given.
var ErrMapToward = errors.New("the map is toward another rulebook")

// RuleMapOf is the map of book toward the rulebook toward, from book's
// declaration decl and its replaced_by pointers. A row's mark is compare's
// where it can compare the two rules, else the declared one, marked
// declared. A retired rule of book with a replaced_by and no row of its own
// takes the row of the first rule its replaced_by chain reaches that has
// one, with the reason "replaced by" and the id; with none, it is mapped to
// nothing. The findings are each row whose rule arrived at is retired in
// toward or is not there, each whose rule left is retired with no
// replaced_by, and each declared row whose rule left book does not hold.
// The same inputs give the same map, whatever the order of the declared
// rows.
func RuleMapOf(book model.Book, decl model.RuleMapDecl, toward model.Book, compare Compare) (RuleMap, []MapFinding, error) {
	if decl.Toward != toward.Identity.Name {
		return RuleMap{}, nil, fmt.Errorf("%w: it is toward %q, and the rulebook given is %q", ErrMapToward, decl.Toward, toward.Identity.Name)
	}
	declared, err := declaredRows(decl)
	if err != nil {
		return RuleMap{}, nil, err
	}
	here := rulesByID(book)
	m := mapper{toward: toward, there: rulesByID(toward), compare: compare}
	out := RuleMap{Rulebook: book.Identity.Name, Toward: toward.Identity.Name}
	for _, r := range book.Rules {
		from, reason, ok := rowFor(r, here, declared)
		if !ok {
			continue
		}
		if _, own := declared[r.ID]; own && r.Status == model.Retired && r.ReplacedBy == "" {
			m.find(r.ID, fmt.Sprintf("%s is retired with nothing to replace it, and the map still carries it", r.ID))
		}
		out.Rows = append(out.Rows, m.row(r, from, reason))
	}
	for _, row := range decl.Rows {
		if _, ok := here[row.Left]; !ok {
			m.find(row.Left, fmt.Sprintf("the map carries %s, which %s does not hold", row.Left, book.Identity.Name))
		}
	}
	if err := canon.SortByID(out.Rows, func(r MapRow) string { return string(r.Left) }); err != nil {
		return RuleMap{}, nil, fmt.Errorf("sort the map rows: %w", err)
	}
	slices.SortStableFunc(m.findings, func(a, b MapFinding) int { return canon.Compare(string(a.Left), string(b.Left)) })
	return out, m.findings, nil
}

// declaredRows is decl's rows by the rule left; a rule left mapped twice is
// an error.
func declaredRows(decl model.RuleMapDecl) (map[model.RuleID]model.RuleMapRow, error) {
	out := make(map[model.RuleID]model.RuleMapRow, len(decl.Rows))
	for _, row := range decl.Rows {
		if _, twice := out[row.Left]; twice {
			return nil, fmt.Errorf("the map toward %q maps %s twice", decl.Toward, row.Left)
		}
		out[row.Left] = row
	}
	return out, nil
}

// rowFor is the row r takes and its reason: its own declared row, or, for a
// retired rule with a replaced_by, the row its chain reaches or none. A rule
// that takes no row gives false.
func rowFor(r model.Rule, here map[model.RuleID]model.Rule, declared map[model.RuleID]model.RuleMapRow) (model.RuleMapRow, string, bool) {
	if from, ok := declared[r.ID]; ok {
		return from, from.Reason, true
	}
	if r.Status != model.Retired || r.ReplacedBy == "" {
		return model.RuleMapRow{}, "", false
	}
	reason := ReasonReplacedBy + " " + string(r.ReplacedBy)
	if from, ok := chainRow(r, here, declared); ok {
		return from, reason, true
	}
	return model.RuleMapRow{Left: r.ID, Mark: model.MapNone}, reason, true
}

// mapper builds a map's rows toward one rulebook and gathers its findings.
type mapper struct {
	toward   model.Book
	there    map[model.RuleID]model.Rule
	compare  Compare
	findings []MapFinding
}

func (m *mapper) find(left model.RuleID, message string) {
	m.findings = append(m.findings, MapFinding{Left: left, Message: message})
}

// row is left's row from the row from, with reason: compare's mark where the
// rule arrived at is in toward and not retired and compare can tell, else
// from's mark, flagged declared. A row arriving at a rule toward does not
// hold, or holds retired, is a finding.
func (m *mapper) row(left model.Rule, from model.RuleMapRow, reason string) MapRow {
	row := MapRow{Left: left.ID, Arrived: from.Arrived, Mark: from.Mark, Reason: reason}
	if from.Mark == model.MapNone {
		return row
	}
	arrived, ok := m.there[from.Arrived]
	switch {
	case !ok:
		m.find(left.ID, fmt.Sprintf("%s arrives at %s, which %s does not hold", left.ID, from.Arrived, m.toward.Identity.Name))
		row.Declared = true
	case arrived.Status == model.Retired:
		m.find(left.ID, fmt.Sprintf("%s arrives at %s, which is retired in %s", left.ID, from.Arrived, m.toward.Identity.Name))
		row.Declared = true
	default:
		if mark, ok := m.compare(left, arrived); ok {
			row.Mark = mark
		} else {
			row.Declared = true
		}
	}
	return row
}

// chainRow is the declared row of the first rule r's replaced_by chain
// reaches that has one. A chain that leaves the book or comes back to a rule
// it passed has none.
func chainRow(r model.Rule, here map[model.RuleID]model.Rule, declared map[model.RuleID]model.RuleMapRow) (model.RuleMapRow, bool) {
	seen := map[model.RuleID]bool{r.ID: true}
	for next := r.ReplacedBy; next != "" && !seen[next]; {
		if row, ok := declared[next]; ok {
			return row, true
		}
		seen[next] = true
		n, ok := here[next]
		if !ok {
			break
		}
		next = n.ReplacedBy
	}
	return model.RuleMapRow{}, false
}

func rulesByID(b model.Book) map[model.RuleID]model.Rule {
	out := make(map[model.RuleID]model.Rule, len(b.Rules))
	for _, r := range b.Rules {
		out[r.ID] = r
	}
	return out
}

// Path is where a release folder holds m.
func (m RuleMap) Path() string { return RuleMapDir + "/" + m.Toward + ".json" }

// Encode is m as the file release/rulemap/<toward>.json: canonical JSON in
// canon's document layout, with the file's format version. The bytes depend
// on m alone.
func (m RuleMap) Encode() ([]byte, error) {
	rows := make(canon.Array, 0, len(m.Rows))
	for _, r := range m.Rows {
		o := canon.Object{"left": canon.String(r.Left), "mark": canon.String(r.Mark), "reason": canon.String(r.Reason), "declared": canon.Bool(r.Declared)}
		if r.Arrived != "" {
			o["arrived"] = canon.String(r.Arrived)
		}
		rows = append(rows, o)
	}
	out, err := canon.Encode(canon.Object{
		"format": canon.Int(RuleMapFormat), "rulebook": canon.String(m.Rulebook), "toward": canon.String(m.Toward), "rows": rows,
	}, canon.Document)
	if err != nil {
		return nil, fmt.Errorf("encode the rule map: %w", err)
	}
	return out, nil
}

// ReadRuleMap reads a file Encode wrote.
func ReadRuleMap(data []byte) (model.BundleRuleMap, error) {
	doc, err := ordered.ParseJSON(data)
	head, ok := doc.(*ordered.Map)
	if err != nil || !ok {
		return model.BundleRuleMap{}, refuse(FileNotPlain, "a rule map is not one object that can be read")
	}
	if head.Val("format") != int64(RuleMapFormat) {
		return model.BundleRuleMap{}, refuse(FileNotPlain, "a rule map is not of the format this gragas reads")
	}
	out := model.BundleRuleMap{Toward: head.Str("toward")}
	for _, m := range ordered.Maps(head.List("rows")) {
		out.Rows = append(out.Rows, model.RuleMapRow{Left: model.RuleID(m.Str("left")), Arrived: model.RuleID(m.Str("arrived")),
			Mark: model.MapMark(m.Str("mark")), Reason: m.Str("reason")})
	}
	return out, nil
}
