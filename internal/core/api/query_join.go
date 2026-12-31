package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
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
	read := make([]map[string][]tableRow, len(books))
	for i, b := range books {
		read[i] = map[string][]tableRow{}
		for _, f := range b.files {
			rows, err := rowsIn(f)
			if err != nil {
				return nil, fmt.Errorf("%s of the rulebook %s: %w", f.Name, b.name, err)
			}
			read[i][f.Name] = rows
		}
	}
	j := &joining{books: books, keys: keyedBy(), out: map[string][]tableRow{}, held: map[string]heldRow{}, said: map[string]bool{}}
	for i := range books {
		r := j.renamesOf(i, read, rules)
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

// pathsApart refuses the i-th rulebook where it and an earlier one give a tag
// that is one in every rulebook by other paths: their patterns would be summed,
// and a rule of either would reach the files of the other's.
func pathsApart(books []namedTables, read []map[string][]tableRow, i int) error {
	mine := sharedPaths(read[i])
	for k := range i {
		theirs := sharedPaths(read[k])
		for _, id := range slices.Sorted(maps.Keys(mine)) {
			if other, ok := theirs[id]; ok && other != mine[id] {
				return &queryNotReady{msg: fmt.Sprintf("the rulebooks %s and %s give the tag %s by other paths, and a tag of its dimension is one in every rulebook: pin one of the two", books[k].name, books[i].name, id)}
			}
		}
	}
	return nil
}

// scopeContents are each scope with the tags it takes and leaves.
func scopeContents(t map[string][]tableRow) map[string]string {
	tags := map[string][]string{}
	for _, row := range t["scope_tags.jsonl"] {
		tags[text(row["scope_id"])] = append(tags[text(row["scope_id"])], canonical(row))
	}
	out := contentsBy(t["scopes.jsonl"], "scope_id")
	for id := range out {
		slices.Sort(tags[id])
		out[id] += strings.Join(tags[id], "")
	}
	return out
}

// guideContents are each part's guide: its row of the rulebook's file and its text.
func guideContents(t map[string][]tableRow) map[string]string {
	out := map[string]string{}
	for _, row := range t[format.RulebookRowFile] {
		// the store refuses what is no list, so a failure here leaves none
		guides, err := objects(row, "guides")
		if err != nil {
			continue
		}
		for _, g := range guides {
			out[text(g["part"])] = canonical(g)
		}
	}
	for _, row := range t[guideRowsFile] {
		out[text(row["part"])] += canonical(row)
	}
	return out
}

// apply writes one later rulebook's rows with the ids of the joined tables.
func (r renames) apply(tables map[string][]tableRow) error {
	for file, rows := range tables {
		for _, row := range rows {
			if err := r.row(file, row); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r renames) row(file string, row tableRow) error {
	switch file {
	case format.RuleLinesFile:
		return r.line(row)
	case format.RulebookRowFile:
		var lost error
		err := eachOf(row, "guides", func(g tableRow) {
			rename(g, "part", r.documents)
			rename(g, "source_id", r.sources)
			lost = errors.Join(lost, renameList(g, "tags", func(id string) string { return to(r.tags, id) }))
		})
		return errors.Join(err, lost)
	case guideRowsFile:
		rename(row, "part", r.documents)
		return nil
	}
	for column, ids := range map[string]map[string]string{
		"rule_id": r.rules, "related_rule_id": r.rules, "replaced_by_rule_id": r.rules, "tightens": r.rules,
		"source_id": r.sources, "decision_id": r.decisions, "decision": r.decisions, "term_id": r.terms,
		"supersedes": r.decisions, "superseded_by": r.decisions,
		"scope_id": r.scopes, "document_id": r.documents,
		"tag_id": r.tags, "related_tag_id": r.tags,
	} {
		rename(row, column, ids)
	}
	switch file {
	case "tags.jsonl":
		// a renamed tag's siblings are its own rulebook's, so its position
		// among them is not one among the first's
		if strings.Contains(text(row["tag_id"]), ":") {
			delete(row, "position")
		}
	case "sources.jsonl":
		r.locator(row)
	case "decisions.jsonl":
		return r.cited(row)
	}
	return nil
}

// cited renames what a decision rests on.
func (r renames) cited(row tableRow) error {
	if err := renameList(row, "cited_rules", func(id string) string { return to(r.rules, id) }); err != nil {
		return err
	}
	if err := renameList(row, "cited_sources", func(id string) string { return to(r.sources, id) }); err != nil {
		return err
	}
	// a cited binding is written <rule id> <tool> <key>
	return renameList(row, "cited_bindings", func(cited string) string {
		id, rest, _ := strings.Cut(cited, " ")
		return to(r.rules, id) + " " + rest
	})
}

func rename(row tableRow, column string, ids map[string]string) {
	if out, ok := ids[text(row[column])]; ok {
		row[column] = jsonString(out)
	}
}

// encoded is v as a value of a row.
func encoded(v any) (json.RawMessage, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("write a row: %w", err)
	}
	return data, nil
}

// given says whether the row holds a value in column.
func given(row tableRow, column string) bool {
	return row[column] != nil && string(row[column]) != "null"
}

func renameList(row tableRow, column string, renamed func(string) string) error {
	if !given(row, column) {
		return nil
	}
	var list []string
	if err := json.Unmarshal(row[column], &list); err != nil {
		return fmt.Errorf("%s is no list of ids: %w", column, err)
	}
	for i, id := range list {
		list[i] = renamed(id)
	}
	data, err := encoded(list)
	row[column] = data
	return err
}

// locator renames the decision a source of the rulebook's own stands on.
func (r renames) locator(row tableRow) {
	if text(row["kind"]) != "own-decision" {
		return
	}
	id, prefixed := strings.CutPrefix(text(row["locator"]), "decision:")
	if out, ok := r.decisions[id]; ok {
		if prefixed {
			out = "decision:" + out
		}
		row["locator"] = jsonString(out)
	}
}

// objects are the items of the list in column.
func objects(row tableRow, column string) ([]tableRow, error) {
	if !given(row, column) {
		return nil, nil
	}
	var list []tableRow
	if err := json.Unmarshal(row[column], &list); err != nil {
		return nil, fmt.Errorf("%s is no list of objects: %w", column, err)
	}
	return list, nil
}

// eachOf changes each object of the list in column.
func eachOf(row tableRow, column string, change func(tableRow)) error {
	list, err := objects(row, column)
	if err != nil || list == nil {
		return err
	}
	for _, item := range list {
		change(item)
	}
	data, err := encoded(list)
	row[column] = data
	return err
}

// line renames the ids of one rule's line.
func (r renames) line(row tableRow) error {
	rename(row, "id", r.rules)
	rename(row, "replaced_by", r.rules)
	if err := renameList(row, "aliases", func(id string) string { return to(r.rules, id) }); err != nil {
		return err
	}
	if err := renameList(row, "tags", func(id string) string { return to(r.tags, id) }); err != nil {
		return err
	}
	if err := renameList(row, "scopes", func(id string) string { return to(r.scopes, id) }); err != nil {
		return err
	}
	for column, change := range map[string]func(tableRow){
		"sources":    func(t tableRow) { rename(t, "ref", r.sources) },
		"exemptions": func(t tableRow) { rename(t, "scope", r.scopes) },
		"bindings":   func(t tableRow) { rename(t, "tightens", r.rules) },
	} {
		if err := eachOf(row, column, change); err != nil {
			return err
		}
	}
	if err := inObject(row, "reasoning", func(in tableRow) error {
		rename(in, "decision", r.decisions)
		return nil
	}); err != nil {
		return err
	}
	return inObject(row, "relations", func(in tableRow) error {
		for relation := range in {
			if err := renameList(in, relation, func(id string) string { return to(r.rules, id) }); err != nil {
				return err
			}
		}
		return nil
	})
}

// inObject changes the object in column.
func inObject(row tableRow, column string, change func(tableRow) error) error {
	if !given(row, column) {
		return nil
	}
	var in tableRow
	if err := json.Unmarshal(row[column], &in); err != nil {
		return fmt.Errorf("%s of %s is no object: %w", column, text(row["id"]), err)
	}
	if err := change(in); err != nil {
		return err
	}
	data, err := encoded(in)
	row[column] = data
	return err
}

// joining is the joined tables as they grow.
type joining struct {
	books []namedTables
	keys  map[string][]string
	out   map[string][]tableRow
	// held is the row under each file and key, and the rulebook it came from.
	held map[string]heldRow
	said map[string]bool
	rows []tableRow
}

type heldRow struct {
	book int
	row  tableRow
}

// say adds one row of row_rulebooks, once.
func (j *joining) say(table, id, rulebook string, content any) {
	key := table + "\x00" + id + "\x00" + rulebook
	if j.said[key] {
		return
	}
	j.said[key] = true
	row := tableRow{"table_name": jsonString(table), "row_id": jsonString(id), "rulebook": jsonString(rulebook)}
	if content != nil {
		row["content"] = json.RawMessage(canonical(content))
	}
	j.rows = append(j.rows, row)
}

// clash records both sides of a key two rulebooks hold with two contents.
func (j *joining) clash(table, id string, first heldRow, book int, row tableRow) {
	j.say(table, id, j.books[first.book].name, first.row)
	j.say(table, id, j.books[book].name, row)
}

// add takes the i-th rulebook's rows.
func (j *joining) add(i int, tables map[string][]tableRow, r renames) error {
	if err := j.numberOn(tables["rule_history.jsonl"]); err != nil {
		return err
	}
	for _, file := range slices.Sorted(maps.Keys(tables)) {
		for _, row := range tables[file] {
			if file == format.RulebookRowFile {
				if err := j.rulebookRow(i, row); err != nil {
					return err
				}
				continue
			}
			id := text(row["rule_id"])
			if file == format.RuleLinesFile {
				id = text(row["id"])
			}
			if !r.shared[id] {
				j.put(i, file, row)
			}
		}
	}
	return nil
}

// numberOn numbers a rulebook's history on from the rows already joined.
func (j *joining) numberOn(history []tableRow) error {
	last := 0
	for _, row := range j.out["rule_history.jsonl"] {
		n, err := strconv.Atoi(string(row["number"]))
		if err != nil {
			return fmt.Errorf("a row of the history has no number: %w", err)
		}
		last = max(last, n)
	}
	for _, row := range history {
		n, err := strconv.Atoi(string(row["number"]))
		if err != nil {
			return fmt.Errorf("a row of the history has no number: %w", err)
		}
		row["number"] = json.RawMessage(strconv.Itoa(last + n))
	}
	return nil
}

// keyOf is the key of a row of file, its values parted by a space. A table with
// none is keyed by the whole row.
func (j *joining) keyOf(file string, row tableRow) string {
	key := j.keys[file]
	switch file {
	case "tag_matchers.jsonl":
		// the store numbers them, and two rulebooks number theirs alike
		delete(row, "matcher_id")
		key = nil
	case guideRowsFile:
		key = []string{"part"}
	}
	if key == nil {
		return canonical(row)
	}
	parts := make([]string, len(key))
	for i, c := range key {
		parts[i] = strings.Trim(string(row[c]), `"`)
	}
	return strings.Join(parts, " ")
}

// put takes one row. A row of a key not seen stands as it is; one that says
// what the held row says is that row; any other is recorded with the rulebook
// of each side, and the earlier one's row stands in the table.
func (j *joining) put(i int, file string, row tableRow) {
	key := j.keyOf(file, row)
	at := file + "\x00" + key
	first, ok := j.held[at]
	switch {
	case !ok:
		j.held[at] = heldRow{book: i, row: row}
		j.out[file] = append(j.out[file], row)
	case first.book == i:
		// the rulebook's own two rows: the store says what is wrong with them
		j.out[file] = append(j.out[file], row)
	case canonical(first.row) != canonical(row):
		j.clash(strings.TrimSuffix(file, ".jsonl"), key, first, i, row)
	}
}

// listKey is a list of the rulebook's row that one of its tables is filled
// from, and the field that keys each item.
type listKey struct{ column, table, key string }

func listKeys() []listKey {
	return []listKey{
		{"owners", "rulebook_owners", "owner_id"},
		{"extends", "rulebook_extends", "other_rulebook"},
		{"imports", "rulebook_imports", "other_rulebook"},
		{"tested_tools", "tested_tools", "tool_id"},
		{"tested_plugins", "tested_plugins", "name"},
		{"tested_adapters", "tested_adapters", "name"},
		{"guides", "documents", "part"},
		{"checker_modules", "checkers", "checker"},
	}
}

// rulebookRow joins the one row of a rulebook's file into the first one's: its
// lists item by item, and the rest of it the first's, each other one recorded.
func (j *joining) rulebookRow(i int, row tableRow) error {
	file := format.RulebookRowFile
	if len(j.out[file]) == 0 {
		j.out[file] = []tableRow{maps.Clone(row)}
		j.held[file] = heldRow{book: i, row: row}
	}
	into, first := j.out[file][0], j.held[file]
	if first.book != i {
		j.say("rulebook", j.books[first.book].name, j.books[first.book].name, first.row)
		j.say("rulebook", j.books[i].name, j.books[i].name, row)
	}
	smallerLimit(into, row, "agents_max_file_bytes")
	for _, l := range listKeys() {
		if err := j.list(i, l, row, into); err != nil {
			return err
		}
	}
	return nil
}

// smallerLimit writes into into the limit of column that row sets, where it is
// the smaller of the two or into sets none: the smaller holds, as in link.Join.
func smallerLimit(into, row tableRow, column string) {
	limit := func(r tableRow) int {
		n, err := strconv.Atoi(string(r[column]))
		if err != nil {
			return 0
		}
		return n
	}
	if n, had := limit(row), limit(into); n > 0 && (had == 0 || n < had) {
		into[column] = row[column]
	}
}

// list adds to the list of into the items of row's that no earlier rulebook
// holds.
func (j *joining) list(i int, l listKey, row, into tableRow) error {
	items, err := objects(row, l.column)
	if err != nil {
		return err
	}
	all, err := objects(into, l.column)
	if err != nil {
		return err
	}
	first := j.held[format.RulebookRowFile].book == i
	for _, item := range items {
		id := text(item[l.key])
		at := format.RulebookRowFile + "\x00" + l.column + "\x00" + id
		had, ok := j.held[at]
		switch {
		case !ok:
			j.held[at] = heldRow{book: i, row: item}
			if !first {
				all = append(all, item)
			}
		case had.book != i && canonical(had.row) != canonical(item):
			j.clash(l.table, id, had, i, item)
		}
	}
	if first || all == nil {
		return nil
	}
	data, err := encoded(all)
	into[l.column] = data
	return err
}

// files are the joined rows as the store reads them.
func (j *joining) files() ([]model.StoreFile, error) {
	if len(j.rows) > 0 {
		j.out[rowRulebooksTable+".jsonl"] = j.rows
	}
	var out []model.StoreFile
	for _, name := range slices.Sorted(maps.Keys(j.out)) {
		var data []byte
		for _, row := range j.out[name] {
			line, err := encoded(row)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			data = append(append(data, line...), '\n')
		}
		out = append(out, model.StoreFile{Name: name, Data: data})
	}
	return out, nil
}
