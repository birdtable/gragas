package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// The tables of several rulebooks are joined as link.Join joins their books:
// an id is as the project writes it, the first rulebook's as it is and a later
// one's with its name before it, and a rule two of them hold alike stands once.
// A tag that two give to other paths is two tags, so that each rule holds over
// the files its own rulebook says.

// namedTables are the table files of one rulebook under the name the pin gives it.
type namedTables struct {
	name  string
	files []model.StoreFile
	// cut is set on a private rulebook's in a project not marked private.
	cut bool
}

// tableRow is one line of a table file, its values as the file writes them.
type tableRow = map[string]json.RawMessage

const (
	rowRulebooksTable = "row_rulebooks"
	guideRowsFile     = "guide_files.jsonl"
)

// keyedBy are the columns that are the key of each table file's rows.
func keyedBy() map[string][]string {
	out := map[string][]string{}
	for _, t := range slices.Concat(contract.Tables(), contract.StandingTables(), contract.HistoryTables(), contract.LineTables()) {
		out[t.Name+".jsonl"] = t.PrimaryKey
	}
	return out
}

// renames are the ids of one rulebook's rows as the joined tables write them,
// by what they are ids of. An id that is not here stands as it is.
type renames struct {
	rules, sources, decisions, terms, scopes, documents, tags map[string]string
	// shared are the rules an earlier rulebook holds alike, whose rows are its.
	shared map[string]bool
}

func to(m map[string]string, id string) string {
	if out, ok := m[id]; ok {
		return out
	}
	return id
}

// joinTables is the table files of the rulebooks as one, with the table that
// says which rulebook a row is from. rules are the joined book's.
func joinTables(books []namedTables, rules []model.Rule) ([]model.StoreFile, error) {
	read, err := readBooks(books)
	if err != nil {
		return nil, err
	}
	j := &joining{books: books, keys: keyedBy(), out: map[string][]tableRow{}, held: map[string]heldRow{}, said: map[string]bool{}}
	for i := range books {
		r := j.renamesOf(i, read, rules)
		// a cut rulebook holds no row of a rule it shares, so it is not the
		// one a later rulebook's rows are left to
		if slices.ContainsFunc(books[:i], func(b namedTables) bool { return b.cut }) {
			r.ownAfterCut(books, i, rules)
		}
		if i > 0 {
			if err := pathsApart(books, read, i); err != nil {
				return nil, err
			}
			if err := r.apply(read[i]); err != nil {
				return nil, fmt.Errorf("the tables of the rulebook %s: %w", books[i].name, err)
			}
		}
		if err := j.add(i, read[i], r); err != nil {
			return nil, fmt.Errorf("the tables of the rulebook %s: %w", books[i].name, err)
		}
	}
	for _, r := range rules {
		for _, name := range r.Books {
			j.say("rules", string(r.ID), name, nil)
		}
	}
	return j.files()
}

func rowsIn(f model.StoreFile) ([]tableRow, error) {
	var out []tableRow
	for line := range bytes.Lines(f.Data) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row tableRow
		if err := json.Unmarshal(line, &row); err != nil {
			return nil, fmt.Errorf("a row is not a JSON object: %w", err)
		}
		if row == nil {
			return nil, errors.New("a row is not a JSON object: it is null")
		}
		out = append(out, row)
	}
	return out, nil
}

// text is the string a value holds, empty where it holds none.
func text(v json.RawMessage) string {
	var s string
	if json.Unmarshal(v, &s) != nil {
		return ""
	}
	return s
}

func jsonString(s string) json.RawMessage {
	data, err := json.Marshal(s)
	if err != nil {
		return nil // a string is always written
	}
	return data
}

// canonical is v with its keys in order, so that two rows that say the same are
// the same bytes.
func canonical(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var x any
	if d.Decode(&x) != nil {
		return string(data)
	}
	out, err := json.Marshal(x)
	if err != nil {
		return string(data)
	}
	return string(out)
}

// renamesOf says how the rows of the i-th rulebook are written. A source and a
// decision of a later one always take its name; a term, a scope and a guide
// take it where an earlier rulebook holds the id with other contents.
func (j *joining) renamesOf(i int, read []map[string][]tableRow, rules []model.Rule) renames {
	r := renames{
		rules: map[string]string{}, sources: map[string]string{}, decisions: map[string]string{},
		terms: map[string]string{}, scopes: map[string]string{}, documents: map[string]string{}, tags: map[string]string{},
		shared: map[string]bool{},
	}
	if i == 0 {
		return r
	}
	own, prefix := read[i], j.books[i].name+":"
	r.ruleNames(j.books[i].name, rules)
	for _, row := range own["sources.jsonl"] {
		r.sources[text(row["source_id"])] = prefix + text(row["source_id"])
	}
	for _, row := range own["decisions.jsonl"] {
		r.decisions[text(row["decision_id"])] = prefix + text(row["decision_id"])
	}
	differing(r.terms, prefix, read[:i+1], func(t map[string][]tableRow) map[string]string { return contentsBy(t["terms.jsonl"], "term_id") })
	differing(r.tags, prefix, read[:i+1], tagPaths)
	// a scope is compared by the tags it is written with
	for _, row := range own["scope_tags.jsonl"] {
		rename(row, "tag_id", r.tags)
	}
	differing(r.scopes, prefix, read[:i+1], scopeContents)
	differing(r.documents, prefix, read[:i+1], guideContents)
	return r
}

// ruleNames fills in how a later rulebook's rules are written, and which of
// them an earlier one already holds. Both are the joined book's to say: a rule
// that names the rulebook among its own is that rulebook's rule of the id
// without the name of a book before it.
func (r renames) ruleNames(book string, rules []model.Rule) {
	own := func(id model.RuleID) string {
		if _, rest, booked := id.Booked(); booked {
			return string(rest)
		}
		return string(id)
	}
	for _, rule := range rules {
		if !slices.Contains(rule.Books, book) {
			continue
		}
		r.rules[own(rule.ID)] = string(rule.ID)
		for _, alias := range rule.Aliases {
			r.rules[own(alias)] = string(alias)
		}
		if rule.Books[0] != book {
			r.shared[string(rule.ID)] = true
		}
	}
}

// ownAfterCut takes out of the shared rules each one that no rulebook before
// the i-th holds uncut: its rows are then this rulebook's to give.
func (r renames) ownAfterCut(books []namedTables, i int, rules []model.Rule) {
	whole := map[string]bool{}
	for _, b := range books[:i] {
		if !b.cut {
			whole[b.name] = true
		}
	}
	for _, rule := range rules {
		if !slices.ContainsFunc(rule.Books, func(name string) bool { return whole[name] }) {
			delete(r.shared, string(rule.ID))
		}
	}
}

// differing puts in into each id of the last rulebook of read whose contents,
// as of gives them, an earlier one holds otherwise.
func differing(into map[string]string, prefix string, read []map[string][]tableRow, of func(map[string][]tableRow) map[string]string) {
	mine := of(read[len(read)-1])
	for _, earlier := range read[:len(read)-1] {
		theirs := of(earlier)
		for id, content := range mine {
			if other, ok := theirs[id]; ok && other != content {
				into[id] = prefix + id
			}
		}
	}
}

func contentsBy(rows []tableRow, id string) map[string]string {
	out := map[string]string{}
	for _, row := range rows {
		out[text(row[id])] = canonical(row)
	}
	return out
}

// oneTag is whether a tag of dimension is one tag in every rulebook: a pin names
// a part and a kind by the tag alone, and the ids of all four have a form that
// holds no rulebook's name.
func oneTag(dimension string) bool {
	switch dimension {
	case "layer", "part", "concern", "kind":
		return true
	}
	return false
}

// matchersOf are each tag of t with its dimension and its matchers, sorted.
func matchersOf(t map[string][]tableRow) (dimension map[string]string, matchers map[string][][2]string) {
	dimension, matchers = map[string]string{}, map[string][][2]string{}
	for _, row := range t["tags.jsonl"] {
		dimension[text(row["tag_id"])] = text(row["dimension_id"])
	}
	for _, row := range t["tag_matchers.jsonl"] {
		id := text(row["tag_id"])
		matchers[id] = append(matchers[id], [2]string{text(row["matcher_kind"]), text(row["pattern"]) + text(row["name"])})
	}
	for _, of := range matchers {
		slices.SortFunc(of, func(a, b [2]string) int { return slices.Compare(a[:], b[:]) })
	}
	return dimension, matchers
}

// tagPaths are each tag that may be two, with what tells it from another of its
// id: all its matchers where a path gives it, since the patterns of an agent
// file are summed by the tag's id, and nothing where none does.
func tagPaths(t map[string][]tableRow) map[string]string {
	dimension, matchers := matchersOf(t)
	out := map[string]string{}
	for id, of := range dimension {
		if oneTag(of) {
			continue
		}
		out[id] = ""
		if slices.ContainsFunc(matchers[id], isPath) {
			out[id] = canonical(matchers[id])
		}
	}
	return out
}

func isPath(m [2]string) bool { return m[0] == "path" }

// sharedPaths are each tag that is one in every rulebook with the paths that
// give it.
func sharedPaths(t map[string][]tableRow) map[string]string {
	dimension, matchers := matchersOf(t)
	out := map[string]string{}
	for id, of := range dimension {
		if oneTag(of) {
			var paths []string
			for _, m := range matchers[id] {
				if isPath(m) {
					paths = append(paths, m[1])
				}
			}
			out[id] = strings.Join(paths, "\x00")
		}
	}
	return out
}
