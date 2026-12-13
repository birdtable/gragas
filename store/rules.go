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
	"unicode/utf8"

	"github.com/birdtable/go-files/write"
)

// exemptionLine is one exemption as a rule line holds it: the scope where the
// rule is off, why, and the sources that back the reason (null when none).
type exemptionLine struct {
	ScopeID string                `json:"scope_id"`
	Reason  string                `json:"reason"`
	Sources []exemptionSourceLine `json:"sources"`
}

// exemptionSourceLine is a source cited for one exemption.
type exemptionSourceLine struct {
	SourceID string  `json:"source_id"`
	Location *string `json:"location"`
	Says     *string `json:"says"`
}

// sourceLine is one source a rule cites: which source, what in the rule it
// backs (its statement or its check), the location in the source, and what the
// source says there.
type sourceLine struct {
	SourceID string  `json:"source_id"`
	Backs    string  `json:"backs"`
	Location *string `json:"location"`
	Says     *string `json:"says"`
}

// relationLine is one relation from a rule to another rule.
type relationLine struct {
	RuleID   string `json:"rule_id"`
	Relation string `json:"relation"`
}

// ruleLine is one rule as a rule file holds it, in typed fields only. Every
// link the rule owns is in its line and is split at load into a table of its
// own: tag_ids, scope_ids, exemptions, sources and relations. Each link list
// is null when there are none (an empty list is refused, so a rule has one
// spelling). pros and cons are lists in the order written, since the order is
// the author's, and [] says there are none. The rule's own tags decide which
// file it is written to (see ruleFileName); nothing is read from the path.
type ruleLine struct {
	RuleID           string          `json:"rule_id"`
	Statement        string          `json:"statement"`
	Strength         string          `json:"strength"`
	Status           string          `json:"status"`
	Origin           string          `json:"origin"`
	Definition       string          `json:"definition"`
	Pros             []string        `json:"pros"`
	Cons             []string        `json:"cons"`
	Decision         *string         `json:"decision"`
	ReplacedByRuleID *string         `json:"replaced_by_rule_id"`
	TagIDs           []string        `json:"tag_ids"`
	ScopeIDs         []string        `json:"scope_ids"`
	Exemptions       []exemptionLine `json:"exemptions"`
	Sources          []sourceLine    `json:"sources"`
	Relations        []relationLine  `json:"relations"`
}

// insertRule puts the rule's short fields in; its reasoning, tags, scopes and
// exemptions go in their own tables, after every rule is in.
func insertRule(exec func(q string, args ...any) error, r ruleLine) error {
	return exec(`INSERT INTO rules (rule_id, statement, strength, status, origin, replaced_by_rule_id) VALUES (?, ?, ?, ?, ?, ?)`,
		r.RuleID, r.Statement, r.Strength, r.Status, r.Origin, r.ReplacedByRuleID)
}

// insertReasoning puts the rule's definition, pros, cons and decision in.
func insertReasoning(exec func(q string, args ...any) error, r ruleLine) error {
	return exec(`INSERT INTO rule_reasoning (rule_id, definition, pros, cons, decision) VALUES (?, ?, ?, ?, ?)`,
		r.RuleID, r.Definition, r.Pros, r.Cons, r.Decision)
}

// readRuleLines reads every .jsonl file below dir, in path order. The files
// are the rulebook's own and the folders they sit in are not read: a file
// moved or renamed loads the same rules (D31).
func readRuleLines(dir string) (rules []ruleLine, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	var names []string
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if base, ok := strings.CutSuffix(p, ".jsonl"); ok && !d.IsDir() {
			names = append(names, base)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	for _, name := range names {
		rows, err := readRuleFile(dir, name)
		if err != nil {
			return nil, err
		}
		rules = append(rules, rows...)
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

// ruleSteps are the inserts that hold a rule and a tag, a scope or an
// exemption together: they run after the rules, tags and scopes are in.
func ruleSteps(exec func(q string, args ...any) error, rules []ruleLine) []loadStep {
	var steps []loadStep
	for _, r := range rules {
		for _, tag := range r.TagIDs {
			steps = append(steps, loadStep{"rule tag", 1, func(int) error {
				return exec(`INSERT INTO rule_tags VALUES (?, ?)`, r.RuleID, tag)
			}})
		}
		for _, sc := range r.ScopeIDs {
			steps = append(steps, loadStep{"rule scope", 1, func(int) error {
				return exec(`INSERT INTO rule_scopes VALUES (?, ?)`, r.RuleID, sc)
			}})
		}
		for _, x := range r.Exemptions {
			steps = append(steps, loadStep{"exemption", 1, func(int) error {
				return exec(`INSERT INTO exemptions (rule_id, scope_id, reason) VALUES (?, ?, ?)`, r.RuleID, x.ScopeID, x.Reason)
			}})
			for _, src := range x.Sources {
				steps = append(steps, loadStep{"exemption source", 1, func(int) error {
					return exec(`INSERT INTO exemption_sources (rule_id, scope_id, source_id, location, says) VALUES (?, ?, ?, ?, ?)`, r.RuleID, x.ScopeID, src.SourceID, src.Location, src.Says)
				}})
			}
		}
		for _, x := range r.Sources {
			steps = append(steps, loadStep{"rule source", 1, func(int) error {
				return exec(`INSERT INTO rule_sources (rule_id, source_id, backs, location, says) VALUES (?, ?, ?, ?, ?)`, r.RuleID, x.SourceID, x.Backs, x.Location, x.Says)
			}})
		}
		for _, x := range r.Relations {
			steps = append(steps, loadStep{"rule relation", 1, func(int) error {
				return exec(`INSERT INTO rule_relations (rule_id, related_rule_id, relation) VALUES (?, ?, ?)`, r.RuleID, x.RuleID, x.Relation)
			}})
		}
	}
	return steps
}

// canonical refuses a rule with a second spelling: pros or cons that are null
// (they are [] when there are none), an empty list where null says none, an
// empty entry of pros or cons, or links not above one another (the link lists
// are sorted, so a merge cannot reorder them unseen).
func (r ruleLine) canonical() error {
	if r.Pros == nil || r.Cons == nil {
		return errors.New("pros or cons is null, which is []")
	}
	if slices.Contains(r.Pros, "") || slices.Contains(r.Cons, "") {
		return errors.New("pros or cons holds an empty entry")
	}
	for name, empty := range map[string]bool{
		"tag_ids":    r.TagIDs != nil && len(r.TagIDs) == 0,
		"scope_ids":  r.ScopeIDs != nil && len(r.ScopeIDs) == 0,
		"exemptions": r.Exemptions != nil && len(r.Exemptions) == 0,
		"sources":    r.Sources != nil && len(r.Sources) == 0,
		"relations":  r.Relations != nil && len(r.Relations) == 0,
	} {
		if empty {
			return fmt.Errorf("%s is [], which is null", name)
		}
	}
	return r.canonicalOrder()
}

// canonicalOrder refuses link lists that are not each above the one before.
func (r ruleLine) canonicalOrder() error {
	for name, l := range map[string][]string{"tag_ids": r.TagIDs, "scope_ids": r.ScopeIDs} {
		if !isAscending(l, func(x string) string { return x }) {
			return fmt.Errorf("%s are not in ascending order, each once", name)
		}
	}
	if !isAscending(r.Exemptions, func(x exemptionLine) string { return x.ScopeID }) {
		return errors.New("exemptions are not in ascending order of their scope_id, each once")
	}
	for _, x := range r.Exemptions {
		if x.Sources != nil && len(x.Sources) == 0 {
			return errors.New("an exemption's sources is [], which is null")
		}
		if !isAscending(x.Sources, func(y exemptionSourceLine) string { return y.SourceID }) {
			return errors.New("an exemption's sources are not in ascending order of source_id, each once")
		}
	}
	if !isAscending(r.Sources, func(x sourceLine) string { return x.SourceID + "\x00" + x.Backs }) {
		return errors.New("sources are not in ascending order of source_id and backs, each once")
	}
	if !isAscending(r.Relations, func(x relationLine) string { return x.RuleID + "\x00" + x.Relation }) {
		return errors.New("relations are not in ascending order of rule_id and relation, each once")
	}
	return nil
}

// isAscending is whether the keys of l are each above the one before.
func isAscending[T any](l []T, key func(T) string) bool {
	for i := 1; i < len(l); i++ {
		if key(l[i]) <= key(l[i-1]) {
			return false
		}
	}
	return true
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

// WriteRules writes every rule back, a rule a line in the order it was loaded,
// with its tags, scopes and exemptions joined back from rule_tags, rule_scopes
// and exemptions. Each goes in the file its tags name (ruleFileName).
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
// a file whose last rule is gone would otherwise bring its rules back at the
// next load. A file is judged by what it is, not by how its name is spelled:
// on a disk that folds case, Go/A.jsonl and go/a.jsonl are one file, and it
// was just written.
func removeStale(root *os.Root, files map[string][]byte) error {
	var written []os.FileInfo
	for name := range files {
		fi, err := root.Stat(name)
		if err != nil {
			return fmt.Errorf("store: write rules: %w", err)
		}
		written = append(written, fi)
	}
	var stale []string
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if _, kept := files[name]; kept || d.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			return nil
		}
		fi, err := root.Stat(name)
		if err != nil {
			return fmt.Errorf("stat %s: %w", name, err)
		}
		if !slices.ContainsFunc(written, func(w os.FileInfo) bool { return os.SameFile(w, fi) }) {
			stale = append(stale, name)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("store: write rules: %w", err)
	}
	for _, name := range stale {
		if err := root.Remove(name); err != nil {
			return fmt.Errorf("store: write rules: %w", err)
		}
	}
	return nil
}

// ruleFiles is each rule file's bytes by its name below the folder, and the
// names in the order they are written.
func (s *Store) ruleFiles(ctx context.Context) (files map[string][]byte, order []string, err error) {
	names, err := s.ruleFileNames(ctx)
	if err != nil {
		return nil, nil, err
	}
	links, err := s.readLinks(ctx)
	if err != nil {
		return nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.rule_id, r.statement, r.strength, r.status, r.origin, d.definition, to_json(d.pros)::VARCHAR, to_json(d.cons)::VARCHAR, d.decision, r.replaced_by_rule_id FROM rules r JOIN rule_reasoning d USING (rule_id) ORDER BY r.rowid`)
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
		links.join(&r)
		line, err := encodeLine(r)
		if err != nil {
			return nil, nil, fmt.Errorf("store: write rules: %w", err)
		}
		name := names[r.RuleID]
		if _, ok := files[name]; !ok {
			order = append(order, name)
		}
		files[name] = append(files[name], line...)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("store: write rules: %w", err)
	}
	slices.Sort(order)
	return files, order, nil
}

// ruleLinks are the link tables of every rule, each rule's rows in the order
// written.
type ruleLinks struct {
	tags, scopes, exempt map[string][][2]string
	exemptionSources     map[[2]string][]exemptionSourceLine
	sources              map[string][]sourceLine
	relations            map[string][]relationLine
}

// readLinks reads the link tables.
func (s *Store) readLinks(ctx context.Context) (l ruleLinks, err error) {
	for _, q := range []struct {
		into  *map[string][][2]string
		query string
	}{
		{&l.tags, `SELECT rule_id, tag_id, '' FROM rule_tags ORDER BY rule_id, tag_id`},
		{&l.scopes, `SELECT rule_id, scope_id, '' FROM rule_scopes ORDER BY rule_id, scope_id`},
		{&l.exempt, `SELECT rule_id, scope_id, reason FROM exemptions ORDER BY rule_id, scope_id`},
	} {
		if *q.into, err = pairs(ctx, s, q.query); err != nil {
			return l, err
		}
	}
	if l.sources, l.relations, err = s.ruleSourcesAndRelations(ctx); err != nil {
		return l, err
	}
	l.exemptionSources, err = s.exemptionSources(ctx)
	return l, err
}

// join puts the rule's links into its line.
func (l ruleLinks) join(r *ruleLine) {
	for _, p := range l.tags[r.RuleID] {
		r.TagIDs = append(r.TagIDs, p[0])
	}
	for _, p := range l.scopes[r.RuleID] {
		r.ScopeIDs = append(r.ScopeIDs, p[0])
	}
	for _, p := range l.exempt[r.RuleID] {
		r.Exemptions = append(r.Exemptions, exemptionLine{ScopeID: p[0], Reason: p[1], Sources: l.exemptionSources[[2]string{r.RuleID, p[0]}]})
	}
	r.Sources, r.Relations = l.sources[r.RuleID], l.relations[r.RuleID]
}

// exemptionSources is each exemption's sources, by rule and scope, in the order
// written.
func (s *Store) exemptionSources(ctx context.Context) (map[[2]string][]exemptionSourceLine, error) {
	type owned struct {
		key  [2]string
		line exemptionSourceLine
	}
	rows, err := queryRows(ctx, s.db, `SELECT rule_id, scope_id, source_id, location, says FROM exemption_sources ORDER BY rule_id, scope_id, source_id`, func(r *sql.Rows) (x owned, e error) {
		e = r.Scan(&x.key[0], &x.key[1], &x.line.SourceID, &x.line.Location, &x.line.Says)
		return
	})
	if err != nil {
		return nil, err
	}
	out := map[[2]string][]exemptionSourceLine{}
	for _, x := range rows {
		out[x.key] = append(out[x.key], x.line)
	}
	return out, nil
}

// ruleSourcesAndRelations is each rule's sources and relations, in the order written.
func (s *Store) ruleSourcesAndRelations(ctx context.Context) (map[string][]sourceLine, map[string][]relationLine, error) {
	type owned[T any] struct {
		rule string
		line T
	}
	srcs, err := queryRows(ctx, s.db, `SELECT rule_id, source_id, backs, location, says FROM rule_sources ORDER BY rule_id, source_id, backs`, func(r *sql.Rows) (x owned[sourceLine], e error) {
		e = r.Scan(&x.rule, &x.line.SourceID, &x.line.Backs, &x.line.Location, &x.line.Says)
		return
	})
	if err != nil {
		return nil, nil, err
	}
	rels, err := queryRows(ctx, s.db, `SELECT rule_id, related_rule_id, relation FROM rule_relations ORDER BY rule_id, related_rule_id, relation`, func(r *sql.Rows) (x owned[relationLine], e error) {
		e = r.Scan(&x.rule, &x.line.RuleID, &x.line.Relation)
		return
	})
	if err != nil {
		return nil, nil, err
	}
	sources, relations := map[string][]sourceLine{}, map[string][]relationLine{}
	for _, x := range srcs {
		sources[x.rule] = append(sources[x.rule], x.line)
	}
	for _, x := range rels {
		relations[x.rule] = append(relations[x.rule], x.line)
	}
	return sources, relations, nil
}

// ruleFileNames is the file each rule is written to. The rulebook's row names
// the dimensions that place a rule, in order (rule_file_dimensions), and a
// rule goes to <tag of the first>/<tag of the next>/....jsonl: the one tag of
// each such dimension among its own tags and the tags they imply. With none
// listed every rule goes to rules.jsonl. gragas's code names no dimension: the
// list, the tags and the closure are the rulebook's data (D31). A rule with no
// tag or two tags of a listed dimension has no one file and is refused.
func (s *Store) ruleFileNames(ctx context.Context) (map[string]string, error) {
	var raw *string
	err := s.db.QueryRowContext(ctx, `SELECT to_json(rule_file_dimensions)::VARCHAR FROM rulebook`).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("store: write rules: %w", err)
	}
	var dims []string
	if raw != nil {
		if err := json.Unmarshal([]byte(*raw), &dims); err != nil {
			return nil, fmt.Errorf("store: write rules: %w", err)
		}
	}
	ids, err := queryRows(ctx, s.db, `SELECT rule_id FROM rules`, func(r *sql.Rows) (id string, e error) {
		e = r.Scan(&id)
		return
	})
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(ids))
	if len(dims) == 0 {
		for _, id := range ids {
			names[id] = "rules.jsonl"
		}
		return names, nil
	}
	held, err := s.ruleDimensionTags(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		var segs []string
		for _, dim := range dims {
			tags := held[[2]string{id, dim}]
			if len(tags) != 1 {
				return nil, fmt.Errorf("store: write rules: rule %q has %d tags of dimension %q, and a rule file is named by one", id, len(tags), dim)
			}
			if err := pathSegment(tags[0]); err != nil {
				return nil, fmt.Errorf("store: write rules: rule %q: %w", id, err)
			}
			segs = append(segs, tags[0])
		}
		names[id] = strings.Join(segs, "/") + ".jsonl"
	}
	return names, nil
}

// ruleDimensionTags is, for each rule and dimension, the tags of that
// dimension the rule has: its own and the ones they imply.
func (s *Store) ruleDimensionTags(ctx context.Context) (map[[2]string][]string, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT rt.rule_id, t.dimension_id, t.tag_id FROM rule_tags rt JOIN tags t USING (tag_id)
UNION SELECT rt.rule_id, t.dimension_id, t.tag_id FROM rule_tags rt JOIN tag_closure c USING (tag_id) JOIN tags t ON t.tag_id = c.implied_tag_id
ORDER BY 1, 2, 3`)
	if err != nil {
		return nil, fmt.Errorf("store: write rules: %w", err)
	}
	out := map[[2]string][]string{}
	for rows.Next() {
		var rule, dim, tag string
		if err := rows.Scan(&rule, &dim, &tag); err != nil {
			return nil, errors.Join(fmt.Errorf("store: write rules: %w", err), closeRows(rows))
		}
		k := [2]string{rule, dim}
		out[k] = append(out[k], tag)
	}
	if err := rows.Err(); err != nil {
		return nil, errors.Join(fmt.Errorf("store: write rules: %w", err), closeRows(rows))
	}
	return out, closeRows(rows)
}

// pathSegment refuses a tag id that cannot be one name in a path: it is data,
// and it must not leave the folder, name another file or be no name.
func pathSegment(tag string) error {
	if tag == "" || tag == "." || tag == ".." || !utf8.ValidString(tag) || strings.ContainsAny(tag, "/\\\x00") {
		return fmt.Errorf("tag %q cannot be a name in a path", tag)
	}
	return nil
}

// scanRule reads one rule's own columns; a list column that is NULL is null.
func scanRule(rows *sql.Rows) (ruleLine, error) {
	var r ruleLine
	var pros, cons *string
	if err := rows.Scan(&r.RuleID, &r.Statement, &r.Strength, &r.Status, &r.Origin, &r.Definition, &pros, &cons, &r.Decision, &r.ReplacedByRuleID); err != nil {
		return r, fmt.Errorf("store: write rules: %w", err)
	}
	for src, dst := range map[*string]*[]string{pros: &r.Pros, cons: &r.Cons} {
		if src == nil {
			continue
		}
		if err := json.Unmarshal([]byte(*src), dst); err != nil {
			return r, fmt.Errorf("store: write rules: %w", err)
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
