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
// once for each area and rule/ once for each rule. In a row {area} is the
// area's number, {rule} the rule's (in area/ the area's first rule's) and
// {matcher} the number the database gives the area's matcher.
//
//go:embed testdata
var seeds embed.FS

const (
	// rulesPerArea is how many rules one area holds. A file has its area's
	// rules and the first rule of every area, so 1 rule in 20 applies to all.
	rulesPerArea = 20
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

// Generated is a file a tool writes there, which the first rule of every
// area names in an exemption by its name.
func (b Book) Generated() string { return "src/area-1/client.gen.ts" }

// Applying is the number of rows that answer which rules apply to Written: the
// first area's rules, and the first rule of each area, which has two scopes and
// so a row for each.
func (b Book) Applying() int { return min(b.rules, rulesPerArea) + 2*b.areas() - 1 }

// ApplyingGenerated is that number for Generated: the first area's rules but
// its first, which its exemption lifts there as it does each area's first.
func (b Book) ApplyingGenerated() int { return min(b.rules, rulesPerArea) - 1 }

func (b Book) areas() int { return (b.rules + rulesPerArea - 1) / rulesPerArea }

// table is the rows of the file name: those written once, then each area's,
// then each rule's.
func (b Book) table(name string) ([]byte, error) {
	var out bytes.Buffer
	w := jsonl.NewWriter(&out)
	for _, part := range []struct {
		folder       string
		copies, step int // step is the rules from one copy's first to the next's
	}{{"once", 1, 1}, {"area", b.areas(), rulesPerArea}, {"rule", b.rules, 1}} {
		seed, err := seeds.ReadFile("testdata/" + part.folder + "/" + name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", part.folder, err)
		}
		for i := range part.copies {
			if err := write(w, string(seed), i*part.step+1); err != nil {
				return nil, fmt.Errorf("%s: %w", part.folder, err)
			}
		}
	}
	return out.Bytes(), nil
}

// write writes each row of seed for the rule numbered rule.
func write(w *jsonl.Writer, seed string, rule int) error {
	area := (rule-1)/rulesPerArea + 1
	rows := strings.NewReplacer(
		"{area}", strconv.Itoa(area),
		"{rule}", strconv.Itoa(rule),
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
