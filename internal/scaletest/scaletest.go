// Package scaletest makes a rulebook of any number of rules, with a project it
// applies to, for the tests that hold what a store costs at scale. The rows it
// repeats are data, one file for each table under testdata, and the tables,
// checks, views and the query come from the contexts that own them, so neither
// this package nor a test that asks through it names a table or a view.
package scaletest

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// seeds are the rows a rulebook is made of: once/ is written one time, area/
// once for each area, rule/ once for each rule, paired/ for 22 rules of each
// 100 and related/ for 27. In a row {area} is the area's number, {rule} the
// rule's (in area/ the area's first rule's), {first} the area's first rule's,
// {matcher} the number the database gives the area's matcher, and {strength}
// and {status} the rule's.
//
//go:embed testdata
var seeds embed.FS

const (
	// rulesPerArea is how many rules one area holds. A file has its area's
	// rules and the first rule of every area, so 1 rule in 20 applies to all.
	rulesPerArea = 20
	// Of an area's rules the first activeRules are active, the next trialRules
	// on trial and the rest proposed, which apply to no file.
	activeRules = 9
	trialRules  = 2
	// onceMatchers is the number of matchers once/ holds, which the database
	// numbers before the first area's.
	onceMatchers = 3
)

// Book is a rulebook of a number of rules, as the files a store loads.
type Book struct {
	rules int
	files []model.StoreFile
}

// Rules makes the book of n rules, and one more every file of the project is
// exempt from, by its package. The same n makes the same bytes.
func Rules(n int) (Book, error) {
	if n < 1 {
		return Book{}, fmt.Errorf("scaletest: a book of %d rules", n)
	}
	b := Book{rules: n}
	names := TableFiles()
	for _, t := range append(contract.Tables(), contract.ProjectTables()...) {
		data, err := b.table(names[t.Name])
		if err != nil {
			return Book{}, fmt.Errorf("scaletest: %s: %w", names[t.Name], err)
		}
		if len(data) > 0 {
			b.files = append(b.files, model.StoreFile{Name: names[t.Name], Data: data})
		}
	}
	return b, nil
}

// Of is the book of the rows a test writes, by table.
func Of(rows map[string][]any) (Book, error) {
	b := Book{}
	names := TableFiles()
	for _, table := range slices.Sorted(maps.Keys(rows)) {
		var out bytes.Buffer
		w := jsonl.NewWriter(&out)
		for _, row := range rows[table] {
			if err := w.Write(row); err != nil {
				return Book{}, fmt.Errorf("scaletest: a row of %s: %w", table, err)
			}
		}
		b.files = append(b.files, model.StoreFile{Name: names[table], Data: out.Bytes()})
	}
	return b, nil
}

// Files are the book's files, one a table, as a load reads them.
func (b Book) Files() []model.StoreFile { return slices.Clone(b.files) }

// EveryRuleOfAFile answers, one "path rule" a row, which rules apply to each
// file: the views of files and of packages together.
func EveryRuleOfAFile(ctx context.Context, rb port.Rulebook) (model.StoreRows, error) {
	rows, err := rb.Select(ctx, "SELECT path, rule_id FROM file_rules UNION SELECT f.path, p.rule_id FROM package_rules p JOIN files f USING (package_id)")
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("scaletest: the rules of each file: %w", err)
	}
	return rows, nil
}

// TableFiles is the file of each table a Book holds, by table name: what the
// store under test is made with.
func TableFiles() map[string]string {
	out := contract.TableFiles()
	maps.Copy(out, contract.ProjectTableFiles())
	maps.Copy(out, contract.StandingTableFiles())
	maps.Copy(out, contract.HistoryTableFiles())
	return out
}

// Fill is what fills the derived tables, for the store under test to be made
// with, as the wiring makes the product's.
func Fill() []string { return []string{link.FillWords()} }

// Load loads the book into s with every table, check and view of the product.
func (b Book) Load(ctx context.Context, s port.Store) (port.Rulebook, error) {
	tables := slices.Concat(contract.Tables(), contract.ProjectTables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables(), contract.LineTables())
	rb, err := s.Load(ctx, tables, contract.TableChecks(), link.Definitions(), b.files)
	if err != nil {
		return nil, fmt.Errorf("scaletest: load %d rules: %w", b.rules, err)
	}
	return rb, nil
}

// FileRules asks rb which rules apply to the file at path.
func FileRules(ctx context.Context, rb port.Rulebook, path string) (model.StoreRows, error) {
	query, params := link.FileRules(path)
	rows, err := rb.Select(ctx, query, params...)
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("scaletest: the rules of %s: %w", path, err)
	}
	return rows, nil
}

// RuleText asks rb for the statement and the reasoning of the rule id.
func RuleText(ctx context.Context, rb port.Rulebook, id string) (model.StoreRows, error) {
	rows, err := rb.Select(ctx, `SELECT r.statement, w.definition FROM rules r JOIN rule_reasoning w USING (rule_id) WHERE r.rule_id = ?`, id)
	if err != nil {
		return model.StoreRows{}, fmt.Errorf("scaletest: the text of %s: %w", id, err)
	}
	return rows, nil
}

// wholeBook is what a read of the whole book asks for the tables that grow
// with the rules, as format.LoadTables asks it: every row, in its order. A
// stand-in imports no format context, so the queries stand here a second time.
func wholeBook() []string {
	return []string{
		`SELECT rule_id, statement, strength, status, origin, replaced_by_rule_id, review_by, zero_by FROM rules ORDER BY rule_id`,
		`SELECT rule_id, definition, decision FROM rule_reasoning ORDER BY rule_id`,
		`SELECT rule_id, generate_subscripts(pros, 1) AS n, unnest(pros) AS pro FROM rule_reasoning ORDER BY rule_id, n`,
		`SELECT rule_id, generate_subscripts(cons, 1) AS n, unnest(cons) AS con FROM rule_reasoning ORDER BY rule_id, n`,
		`SELECT rt.rule_id, rt.tag_id, t.dimension_id FROM rule_tags AS rt JOIN tags AS t ON t.tag_id = rt.tag_id ORDER BY rt.rule_id, t.dimension_id, rt.tag_id`,
		`SELECT rule_id, related_rule_id, relation FROM rule_relations ORDER BY rule_id, relation, related_rule_id`,
		`SELECT rule_id, source_id, backs, location, says FROM rule_sources ORDER BY rule_id, n`,
		`SELECT * FROM example_pairs ORDER BY rule_id, number`,
		`SELECT * FROM bindings ORDER BY rule_id`,
		`SELECT rule_id, standing FROM rule_standing ORDER BY rule_id`,
	}
}

// WholeBook reads those rows from rb, and answers how many there are.
func WholeBook(ctx context.Context, rb port.Rulebook) (int, error) {
	n := 0
	for _, query := range wholeBook() {
		rows, err := rb.Select(ctx, query)
		if err != nil {
			return 0, fmt.Errorf("scaletest: the whole book: %w", err)
		}
		n += len(rows.Rows)
	}
	return n, nil
}

// Search asks rb for the rules that match text best, best first.
func Search(ctx context.Context, rb port.Rulebook, text string) ([]link.Match, error) {
	found, err := link.SearchWords(ctx, rb, text)
	if err != nil {
		return nil, fmt.Errorf("scaletest: search for %q: %w", text, err)
	}
	return found, nil
}

// Written is a file a person writes in the first area.
func (b Book) Written() string { return "src/area-1/view.ts" }

// Committed is the files of a commit of n: the written file of each of the
// first n areas, so that no two share an area's rules.
func (b Book) Committed(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "src/area-" + strconv.Itoa(i+1) + "/view.ts"
	}
	return out
}

// Generated is a file a tool writes there, which the first rule of every
// area names in an exemption by its name.
func (b Book) Generated() string { return "src/area-1/client.gen.ts" }

// Applying is the number of rows that answer which rules apply to Written: the
// first area's rules in force, and the first rule of each area.
func (b Book) Applying() int { return min(b.rules, activeRules+trialRules) + b.areas() }

func (b Book) areas() int { return (b.rules + rulesPerArea - 1) / rulesPerArea }

// table is the rows of the file name: those written once, then each area's,
// then each rule's.
func (b Book) table(name string) ([]byte, error) {
	var out bytes.Buffer
	w := jsonl.NewWriter(&out)
	for _, part := range []struct {
		folder       string
		copies, step int // step is the rules from one copy's first to the next's
		of           func(rule int) bool
	}{
		{"once", 1, 1, every},
		{"area", b.areas(), rulesPerArea, every},
		{"rule", b.rules, 1, every},
		{"paired", b.rules, 1, paired},
		{"related", b.rules, 1, related},
	} {
		seed, err := seeds.ReadFile("testdata/" + part.folder + "/" + name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", part.folder, err)
		}
		for i := range part.copies {
			rule := i*part.step + 1
			if !part.of(rule) {
				continue
			}
			if err := write(w, string(seed), rule); err != nil {
				return nil, fmt.Errorf("%s: %w", part.folder, err)
			}
		}
	}
	return out.Bytes(), nil
}

// The shares are by the rule's number and no random one, so the same n makes
// the same bytes.
func every(int) bool { return true }

func paired(rule int) bool { return rule*13%100 < 22 }

// An area's first rule relates to none: it is the one the others relate to.
func related(rule int) bool { return rule%rulesPerArea != 1 && rule*11%100 < 27 }

// strengthOf is must for 80 rules of each 100, should for 10 and may for 10.
func strengthOf(rule int) string {
	switch rule % 10 {
	case 8:
		return "should"
	case 9:
		return "may"
	}
	return "must"
}

func statusOf(rule int) string {
	switch at := (rule - 1) % rulesPerArea; {
	case at < activeRules:
		return "active"
	case at < activeRules+trialRules:
		return "trial"
	}
	return "proposed"
}

// write writes each row of seed for the rule numbered rule.
func write(w *jsonl.Writer, seed string, rule int) error {
	area := (rule-1)/rulesPerArea + 1
	rows := strings.NewReplacer(
		"{area}", strconv.Itoa(area),
		"{rule}", strconv.Itoa(rule),
		"{first}", strconv.Itoa((area-1)*rulesPerArea+1),
		"{strength}", strengthOf(rule),
		"{status}", statusOf(rule),
		"{matcher}", strconv.Itoa(area+onceMatchers),
	).Replace(seed)
	r := jsonl.NewReader(strings.NewReader(rows))
	for {
		var row json.RawMessage
		if err := r.Next(&row); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("read a row: %w", err)
		}
		if err := w.Write(row); err != nil {
			return fmt.Errorf("write a row: %w", err)
		}
	}
}
