package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/go-files/write"
)

// exemptionLine is one exemption as a rule line holds it: the scope where the
// rule is off, and why.
type exemptionLine struct {
	Scope  string `json:"scope"`
	Reason string `json:"reason"`
}

// ruleLine is one rule as <part>/<concern>.jsonl holds it. scope is the ids of
// the scopes the rule holds in, and exemptions the scopes where it is off;
// both are null when there are none (an empty list is refused, so a rule has
// one spelling). The other columns are the rule's own and are kept as they are.
type ruleLine struct {
	ID         string          `json:"id"`
	Part       string          `json:"part"`
	Concern    string          `json:"concern"`
	Statement  string          `json:"statement"`
	Strength   string          `json:"strength"`
	Status     string          `json:"status"`
	Origin     string          `json:"origin"`
	Reasoning  json.RawMessage `json:"reasoning"`
	Sources    json.RawMessage `json:"sources"`
	Relations  json.RawMessage `json:"relations"`
	Scope      []string        `json:"scope"`
	Exemptions []exemptionLine `json:"exemptions"`
	Bindings   json.RawMessage `json:"bindings"`
	Pairs      json.RawMessage `json:"pairs"`
	ReplacedBy *string         `json:"replaced_by"`
}

// jsonOrNil is a JSON column's value: null is no value.
func jsonOrNil(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return string(raw)
}

// insertRule puts the rule's own columns in; its scopes and exemptions go in
// their own tables.
func insertRule(exec func(q string, args ...any) error, r ruleLine) error {
	return exec(`INSERT INTO rules (id, part, concern, statement, strength, status, origin, reasoning, sources, relations, bindings, pairs, replaced_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.Part, r.Concern, r.Statement, r.Strength, r.Status, r.Origin,
		jsonOrNil(r.Reasoning), jsonOrNil(r.Sources), jsonOrNil(r.Relations), jsonOrNil(r.Bindings), jsonOrNil(r.Pairs), r.ReplacedBy)
}

// readRuleLines reads every <folder>/<name>.jsonl of dir. The rule's part and
// concern are the line's own fields: nothing is read from the path, so a file
// moved or renamed loads the same rules (D31). Files are read in name order.
func readRuleLines(dir string) (rules []ruleLine, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	folders, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	for _, f := range folders {
		if !f.IsDir() {
			continue
		}
		files, err := fs.ReadDir(root.FS(), f.Name())
		if err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		for _, file := range files {
			base, ok := strings.CutSuffix(file.Name(), ".jsonl")
			if !ok || file.IsDir() {
				continue
			}
			rows, err := readRuleFile(dir, path.Join(f.Name(), base))
			if err != nil {
				return nil, err
			}
			rules = append(rules, rows...)
		}
	}
	return rules, nil
}

// readRuleFile reads one rule file, name being its path below dir without the
// extension, and refuses a rule with a second spelling.
func readRuleFile(dir, name string) ([]ruleLine, error) {
	rows, err := readTable(dir, name, func(ruleLine) []string { return nil })
	if err != nil {
		return nil, err
	}
	for i, r := range rows {
		if err := r.canonical(); err != nil {
			return nil, fmt.Errorf("store: %s.jsonl line %d: %w", name, i+1, err)
		}
	}
	return rows, nil
}

// loadStep is one kind of row to insert, n of them.
type loadStep struct {
	what string
	n    int
	do   func(i int) error
}

// ruleSteps are the inserts that hold a rule and a scope together: they run
// after the rules and the scopes are in.
func ruleSteps(exec func(q string, args ...any) error, rules []ruleLine) []loadStep {
	var steps []loadStep
	for _, r := range rules {
		for _, sc := range r.Scope {
			steps = append(steps, loadStep{"rule scope", 1, func(int) error {
				return exec(`INSERT INTO rule_scopes VALUES (?, ?)`, r.ID, sc)
			}})
		}
		for _, x := range r.Exemptions {
			steps = append(steps, loadStep{"exemption", 1, func(int) error {
				return exec(`INSERT INTO exemptions (rule_id, scope_id, reason) VALUES (?, ?, ?)`, r.ID, x.Scope, x.Reason)
			}})
		}
	}
	return steps
}

// canonical refuses a rule whose scopes or exemptions have a second spelling:
// an empty list (null says none), or ids not above one another (the lists are
// sorted, so a merge cannot reorder them unseen).
func (r ruleLine) canonical() error {
	if r.Scope != nil && len(r.Scope) == 0 {
		return errors.New("scope is [], which is null")
	}
	if r.Exemptions != nil && len(r.Exemptions) == 0 {
		return errors.New("exemptions is [], which is null")
	}
	if !slices.IsSorted(r.Scope) || len(slices.Compact(slices.Clone(r.Scope))) != len(r.Scope) {
		return errors.New("scope ids are not in ascending order, each once")
	}
	for i := 1; i < len(r.Exemptions); i++ {
		if r.Exemptions[i].Scope <= r.Exemptions[i-1].Scope {
			return errors.New("exemptions are not in ascending order of their scope, each once")
		}
	}
	return nil
}

// LoadRulebook reads the rule lines under rulesDir and the table files under
// tablesDir into one store, in one transaction: a rule's scopes and
// exemptions are split into rule_scopes and exemptions, each against the
// scopes of the table files.
func (s *Store) LoadRulebook(ctx context.Context, rulesDir, tablesDir string) error {
	rules, err := readRuleLines(rulesDir)
	if err != nil {
		return err
	}
	return s.loadTables(ctx, tablesDir, rules)
}

// WriteRules writes every rule back as dir/<part>/<concern>.jsonl, a rule a
// line in the order it was read, with its scopes and exemptions joined back
// from rule_scopes and exemptions.
func (s *Store) WriteRules(ctx context.Context, dir string) (err error) {
	files, order, err := s.ruleFiles(ctx)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, name := range order {
		if err := root.MkdirAll(path.Dir(name), 0o750); err != nil {
			return fmt.Errorf("store: write rules: %w", err)
		}
		if err := write.FileIn(root, name, files[name]); err != nil {
			return fmt.Errorf("store: write rules: %w", err)
		}
	}
	return removeStale(root, files)
}

// removeStale removes each rule file of the root that no rule is written to:
// a concern whose last rule is gone would otherwise bring its rules back at
// the next load. A file is judged by what it is, not by how its name is
// spelled: on a disk that folds case, Go/A.jsonl and go/a.jsonl are one file,
// and it was just written.
func removeStale(root *os.Root, files map[string][]byte) error {
	var written []os.FileInfo
	for name := range files {
		fi, err := root.Stat(name)
		if err != nil {
			return fmt.Errorf("store: write rules: %w", err)
		}
		written = append(written, fi)
	}
	folders, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return fmt.Errorf("store: write rules: %w", err)
	}
	for _, f := range folders {
		if !f.IsDir() {
			continue
		}
		if err := removeStaleIn(root, f.Name(), files, written); err != nil {
			return err
		}
	}
	return nil
}

// removeStaleIn removes the rule files of one folder that are not written.
func removeStaleIn(root *os.Root, folder string, files map[string][]byte, written []os.FileInfo) error {
	entries, err := fs.ReadDir(root.FS(), folder)
	if err != nil {
		return fmt.Errorf("store: write rules: %w", err)
	}
	for _, e := range entries {
		name := path.Join(folder, e.Name())
		if _, kept := files[name]; kept || e.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		fi, err := root.Stat(name)
		if err != nil {
			return fmt.Errorf("store: write rules: %w", err)
		}
		if slices.ContainsFunc(written, func(w os.FileInfo) bool { return os.SameFile(w, fi) }) {
			continue
		}
		if err := root.Remove(name); err != nil {
			return fmt.Errorf("store: write rules: %w", err)
		}
	}
	return nil
}

// ruleFiles is each rule file's bytes by its name below the folder, and the
// names in the order they are written.
func (s *Store) ruleFiles(ctx context.Context) (files map[string][]byte, order []string, err error) {
	scopes, err := pairs(ctx, s, `SELECT rule_id, scope_id, '' FROM rule_scopes ORDER BY rule_id, scope_id`)
	if err != nil {
		return nil, nil, err
	}
	exempt, err := pairs(ctx, s, `SELECT rule_id, scope_id, reason FROM exemptions ORDER BY rule_id, scope_id`)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id, part, concern, statement, strength, status, origin, reasoning::VARCHAR, sources::VARCHAR, relations::VARCHAR, bindings::VARCHAR, pairs::VARCHAR, replaced_by FROM rules ORDER BY part, concern, rowid`)
	if err != nil {
		return nil, nil, fmt.Errorf("store: write rules: %w", err)
	}
	defer func() { err = errors.Join(err, closeRows(rows)) }()
	files = map[string][]byte{}
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, nil, err
		}
		for _, p := range scopes[r.ID] {
			r.Scope = append(r.Scope, p[0])
		}
		for _, p := range exempt[r.ID] {
			r.Exemptions = append(r.Exemptions, exemptionLine{Scope: p[0], Reason: p[1]})
		}
		line, err := encodeLine(r)
		if err != nil {
			return nil, nil, fmt.Errorf("store: write rules: %w", err)
		}
		name := path.Join(r.Part, r.Concern+".jsonl")
		if _, ok := files[name]; !ok {
			order = append(order, name)
		}
		files[name] = append(files[name], line...)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("store: write rules: %w", err)
	}
	return files, order, nil
}

// scanRule reads one rule's own columns; a JSON column that is NULL is null.
func scanRule(rows *sql.Rows) (ruleLine, error) {
	var r ruleLine
	var js [5]*string
	if err := rows.Scan(&r.ID, &r.Part, &r.Concern, &r.Statement, &r.Strength, &r.Status, &r.Origin, &js[0], &js[1], &js[2], &js[3], &js[4], &r.ReplacedBy); err != nil {
		return r, fmt.Errorf("store: write rules: %w", err)
	}
	for i, dst := range []*json.RawMessage{&r.Reasoning, &r.Sources, &r.Relations, &r.Bindings, &r.Pairs} {
		*dst = json.RawMessage("null")
		if js[i] != nil {
			*dst = json.RawMessage(*js[i])
		}
	}
	return r, nil
}

// pairs is a query of (rule, a, b) rows grouped by rule, each group in the
// order the query gave.
func pairs(ctx context.Context, s *Store, q string) (out map[string][][2]string, err error) {
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer func() { err = errors.Join(err, closeRows(rows)) }()
	out = map[string][][2]string{}
	for rows.Next() {
		var id string
		var p [2]string
		if err := rows.Scan(&id, &p[0], &p[1]); err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out[id] = append(out[id], p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	return out, nil
}
