package porttest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReadTables says the fake reads a rulebook kept as tables: a load that holds
// its rulebook.json or its rule lines answers the load's queries from the
// files it is handed, so a test writes a book as table files and seeds
// nothing; queries are format.LoadQueries().
func (w *World) ReadTables(queries map[string]string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.loadQueries = queries
}

const (
	rulebookFile  = "rulebook_file.jsonl"
	ruleLinesFile = "rule_lines.jsonl"
)

// fileRows is the rows of the tables a load's files hold, by table name.
type fileRows map[string][]map[string]any

// tableSeed is the rows of queries over files, or false when the files hold no
// rulebook.
func tableSeed(queries map[string]string, defaults map[string]map[string]string, files []model.StoreFile) (map[string]model.StoreRows, bool, error) {
	if !slices.ContainsFunc(files, func(f model.StoreFile) bool { return f.Name == rulebookFile || f.Name == ruleLinesFile }) {
		return nil, false, nil
	}
	t := fileRows{}
	for _, f := range files {
		if err := t.read(f); err != nil {
			return nil, false, fmt.Errorf("%w: %s: %w", port.ErrRulebookRefused, f.Name, err)
		}
	}
	t.fill(defaults)
	t["rule_standing"] = t.standing()
	out := map[string]model.StoreRows{}
	for name, q := range tableQueries() {
		out[queries[name]] = q.rows(t)
	}
	return out, true, nil
}

func (t fileRows) read(f model.StoreFile) error {
	table, lines := strings.CutSuffix(f.Name, ".jsonl")
	if !lines {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(f.Data))
	d.UseNumber()
	for {
		var line json.RawMessage
		if err := d.Decode(&line); err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("decode: %w", err)
		}
		// the store refuses a member named twice, which encoding/json lets by and
		// canon refuses
		if _, err := canon.Decode(line); err != nil {
			if ce, ok := errors.AsType[*canon.Error](err); ok && ce.Kind == canon.DuplicateKey {
				return errors.New("decode: a member is named twice")
			}
			return fmt.Errorf("decode: %w", err)
		}
		var row map[string]any
		member := json.NewDecoder(bytes.NewReader(line))
		member.UseNumber()
		if err := member.Decode(&row); err != nil {
			return fmt.Errorf("decode: %w", err)
		}
		if row == nil {
			return errors.New("decode: a line is null, want an object")
		}
		switch f.Name {
		case rulebookFile:
			t.rulebook(row)
		case ruleLinesFile:
			t.rule(row)
		default:
			t[table] = append(t[table], row)
		}
	}
}

// rulebook is rulebook.json as the rows of the tables it is read into.
func (t fileRows) rulebook(file map[string]any) {
	t["rulebook"] = append(t["rulebook"], file)
	for key, table := range map[string]string{"owners": "rulebook_owners",
		"tested_tools": "tested_tools", "tested_plugins": "tested_plugins", "tested_adapters": "tested_adapters",
		"allow": "rulebook_allows"} {
		t[table] = append(t[table], objects(file[key])...)
	}
	// base is one object, and its name is the row's other_rulebook
	if base, ok := file["base"].(map[string]any); ok {
		row := maps.Clone(base)
		row["other_rulebook"] = base["name"]
		t["rulebook_base"] = append(t["rulebook_base"], row)
	}
	for _, row := range objects(file["bases"]) {
		row = maps.Clone(row)
		row["other_rulebook"] = row["name"]
		t["rulebook_bases"] = append(t["rulebook_bases"], row)
		for _, a := range objects(row["allow"]) {
			a = maps.Clone(a)
			a["other_rulebook"] = row["name"]
			t["rulebook_base_allows"] = append(t["rulebook_base_allows"], a)
		}
	}
}

// rule is one rule line as the rows of the tables it is read into.
func (t fileRows) rule(line map[string]any) {
	id := line["id"]
	add := func(table string, row map[string]any) {
		row["rule_id"] = id
		t[table] = append(t[table], row)
	}
	add("rules", map[string]any{"statement": line["statement"], "strength": line["strength"], "status": line["status"], "origin": line["origin"],
		"replaced_by_rule_id": line["replaced_by"], "review_by": line["review_by"], "zero_by": line["zero_by"], "files": line["files"], "from_rulebook": line["from"], "level": line["level"]})
	for _, s := range list(line["scopes"]) {
		add("rule_scopes", map[string]any{"scope_id": s})
	}
	for _, tag := range list(line["tags"]) {
		add("rule_tags", map[string]any{"tag_id": tag})
	}
	if w, ok := line["reasoning"].(map[string]any); ok {
		add("rule_reasoning", maps.Clone(w))
	}
	for i, s := range objects(line["sources"]) {
		add("rule_sources", map[string]any{"n": int64(i + 1), "source_id": s["ref"], "location": s["where"], "says": s["says"], "backs": s["backs"]})
	}
	for _, a := range list(line["aliases"]) {
		add("rule_aliases", map[string]any{"alias": a})
	}
	if rel, ok := line["relations"].(map[string]any); ok {
		for kind, others := range rel {
			for _, o := range list(others) {
				add("rule_relations", map[string]any{"relation": kind, "related_rule_id": o})
			}
		}
	}
	for _, x := range objects(line["exemptions"]) {
		add("exemptions", map[string]any{"scope_id": x["scope"], "reason": x["reason"]})
	}
	for _, p := range objects(line["pairs"]) {
		add("example_pairs", maps.Clone(p))
	}
	for i, b := range objects(line["bindings"]) {
		row := maps.Clone(b)
		row["n"], row["tool_id"], row["entry_value"] = int64(i+1), b["tool"], b["value"]
		add("bindings", row)
	}
}

func list(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return nil
}

func objects(v any) []map[string]any {
	var out []map[string]any
	for _, x := range list(v) {
		if o, ok := x.(map[string]any); ok {
			out = append(out, o)
		}
	}
	return out
}

// tableQuery is one of the load's queries, as far as a fake that runs no SQL
// answers it: its columns, the rows it takes them from and what orders them.
type tableQuery struct {
	columns string
	from    func(fileRows) []map[string]any
	// order names the cells the rows are sorted by, null last; rows equal in
	// them stay in file order.
	order string
}

func (q tableQuery) rows(t fileRows) model.StoreRows {
	in := slices.Clone(q.from(t))
	slices.SortStableFunc(in, func(a, b map[string]any) int {
		for column := range strings.FieldsSeq(q.order) {
			if c := compareCells(a[column], b[column]); c != 0 {
				return c
			}
		}
		return 0
	})
	out := model.StoreRows{Columns: strings.Fields(q.columns), Rows: [][]any{}}
	for _, row := range in {
		cells := make([]any, len(out.Columns))
		for i, column := range out.Columns {
			cells[i] = cell(row[column])
		}
		out.Rows = append(out.Rows, cells)
	}
	return out
}

// cell is a decoded value as the port carries it: a list or an object is its
// JSON text.
func cell(v any) any {
	switch v := v.(type) {
	case nil, string, bool, int64:
		return v
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n
		}
		return v.String()
	}
	data, err := json.Marshal(v)
	if err != nil {
		return "unencodable: " + err.Error()
	}
	return string(data)
}

func compareCells(a, b any) int {
	x, y := cell(a), cell(b)
	switch {
	case x == nil && y == nil:
		return 0
	case x == nil:
		return 1
	case y == nil:
		return -1
	}
	if i, ok := x.(int64); ok {
		if j, ok := y.(int64); ok {
			return cmp.Compare(i, j)
		}
	}
	return cmp.Compare(fmt.Sprint(x), fmt.Sprint(y))
}

// jsonColumns are the columns the tables declare as JSON.
func jsonColumns() []string {
	return []string{"entry_value", "options", "fills", "shown_by", "owner", "example"}
}

// columnText is the text of v in column, and keep says v is that text already or
// is null. A JSON column holds a string quoted.
func columnText(column string, v any) (out string, keep bool) {
	switch v := v.(type) {
	case nil:
		return "", true
	case string:
		if !slices.Contains(jsonColumns(), column) {
			return "", true
		}
	case bool:
		return strconv.FormatBool(v), false
	}
	data, err := json.Marshal(v)
	if err != nil {
		return "unencodable: " + err.Error(), false
	}
	return string(data), false
}

// text writes the cells of columns as the text a query casts them to.
func text(from func(fileRows) []map[string]any, columns string) func(fileRows) []map[string]any {
	return func(t fileRows) []map[string]any {
		var out []map[string]any
		for _, row := range from(t) {
			row = maps.Clone(row)
			for column := range strings.FieldsSeq(columns) {
				if v, keep := columnText(column, row[column]); !keep {
					row[column] = v
				}
			}
			out = append(out, row)
		}
		return out
	}
}

func table(name string) func(fileRows) []map[string]any {
	return func(t fileRows) []map[string]any { return t[name] }
}

// unnest is one row an item of the list each row of from holds in column,
// with the item as as and its place from 1 as n.
func unnest(from func(fileRows) []map[string]any, column, as string) func(fileRows) []map[string]any {
	return func(t fileRows) []map[string]any {
		var out []map[string]any
		for _, row := range from(t) {
			for i, item := range list(row[column]) {
				one := maps.Clone(row)
				one[as], one["n"] = item, int64(i+1)
				out = append(out, one)
			}
		}
		return out
	}
}

// join is each row of from with the cells of every row of other that has its
// value of on; a row that has none stays only where left.
func join(from func(fileRows) []map[string]any, other, on string, left bool) func(fileRows) []map[string]any {
	return func(t fileRows) []map[string]any {
		var out []map[string]any
		for _, row := range from(t) {
			found := false
			for _, o := range t[other] {
				if row[on] != nil && o[on] == row[on] {
					one := maps.Clone(o)
					maps.Copy(one, row)
					out, found = append(out, one), true
				}
			}
			if !found && left {
				out = append(out, row)
			}
		}
		return out
	}
}

func where(from func(fileRows) []map[string]any, keep func(map[string]any) bool) func(fileRows) []map[string]any {
	return func(t fileRows) []map[string]any {
		return slices.DeleteFunc(slices.Clone(from(t)), func(row map[string]any) bool { return !keep(row) })
	}
}

// allowRows are the lines of allow of the table name under its columns.
func allowRows(name string) func(fileRows) []map[string]any {
	return func(t fileRows) []map[string]any {
		var out []map[string]any
		for _, row := range table(name)(t) {
			one := maps.Clone(row)
			one["rule_id"], one["until_day"] = row["rule"], row["until"]
			out = append(out, one)
		}
		return out
	}
}

// decisionItems is every item of each decision's lists.
func decisionItems(t fileRows) []map[string]any {
	var out []map[string]any
	for name, column := range map[string]string{"rejected": "rejected", "sources": "cited_sources", "rules": "cited_rules", "bindings": "cited_bindings"} {
		for _, row := range unnest(table("decisions"), column, "item")(t) {
			row["list"] = name
			out = append(out, row)
		}
	}
	return out
}

// tableQueries are the load's queries by the short names of
// format.LoadQueries. TestTheStandInReadsTablesAsTheStoreDoes holds them to
// the store.
func tableQueries() map[string]tableQuery {
	scoped := func(name string) func(fileRows) []map[string]any {
		tagged := join(join(table(name), "scope_tags", "scope_id", true), "tags", "tag_id", true)
		return func(t fileRows) []map[string]any {
			var out []map[string]any
			for _, row := range tagged(t) {
				row = maps.Clone(row)
				if v, ok := row["is_excluded"].(bool); ok {
					row["excluded"] = strconv.FormatBool(v)
				}
				out = append(out, row)
			}
			return out
		}
	}
	signs := where(join(table("tag_matchers"), "tags", "tag_id", false), func(row map[string]any) bool {
		kind, dimension := row["matcher_kind"], row["dimension_id"]
		return kind == "file_present" || kind == "dependency" || kind == "path" && (dimension == "part" || dimension == "kind")
	})
	return map[string]tableQuery{
		"rules":          {"rule_id statement strength status origin replaced_by_rule_id review_by zero_by from_rulebook level", table("rules"), "rule_id"},
		"reasoning":      {"rule_id definition decision", table("rule_reasoning"), "rule_id"},
		"files":          {"rule_id n file", unnest(table("rules"), "files", "file"), "rule_id n"},
		"pros":           {"rule_id n pro", unnest(table("rule_reasoning"), "pros", "pro"), "rule_id n"},
		"cons":           {"rule_id n con", unnest(table("rule_reasoning"), "cons", "con"), "rule_id n"},
		"tags":           {"rule_id tag_id dimension_id", join(table("rule_tags"), "tags", "tag_id", false), "rule_id dimension_id tag_id"},
		"relations":      {"rule_id related_rule_id relation", table("rule_relations"), "rule_id relation related_rule_id"},
		"aliases":        {"rule_id alias", table("rule_aliases"), "rule_id alias"},
		"sources":        {"rule_id source_id backs location says", table("rule_sources"), "rule_id n"},
		"standing":       {"rule_id standing", table("rule_standing"), "rule_id"},
		"pairs":          {"rule_id number target", text(table("example_pairs"), "number"), "rule_id number"},
		"bindings":       {"rule_id tool_id target entry entry_value options severity reason misses no_tool fills shown_by rung run_point remedy pair pair_path tightens checker owner n", text(table("bindings"), "entry_value options fills shown_by rung pair owner n"), "rule_id n"},
		"matchers":       {"tag_id matcher_kind pattern", table("tag_matchers"), "tag_id matcher_id"},
		"scopes":         {"rule_id scope_id tag_id dimension_id excluded", scoped("rule_scopes"), "rule_id scope_id dimension_id tag_id"},
		"exemptions":     {"rule_id scope_id reason tag_id dimension_id excluded", scoped("exemptions"), "rule_id scope_id dimension_id tag_id"},
		"terms":          {"term_id definition literal status", table("terms"), "term_id"},
		"cited":          {"source_id kind title locator attribution verified", table("sources"), "source_id"},
		"decisions":      {"decision_id title text who decided_on supersedes superseded_by", table("decisions"), "decided_on position decision_id"},
		"decisionLists":  {"decision_id list n item", decisionItems, "decision_id list n"},
		"rulebook":       {"kind name version language min_engine docs_url explorer_url docs_profile contribution checker_proof licence_rules licence_checker_code licence_presets statement_words reasoning_words trial_releases review_days agents_max_file_bytes checker_second_reviewer decision_required presets_in_tree private", table("rulebook"), ""},
		"owners":         {"owner_id checker_publishers", table("rulebook_owners"), "owner_id"},
		"base":           {"other_rulebook version source fingerprint", table("rulebook_base"), "other_rulebook"},
		"bases":          {"other_rulebook version fingerprint", table("rulebook_bases"), "other_rulebook"},
		"publishers":     {"publisher", unnest(table("rulebook_base"), "publishers", "publisher"), "publisher"},
		"testedTools":    {"tool_id version", table("tested_tools"), "tool_id"},
		"testedPlugins":  {"name version", table("tested_plugins"), "name"},
		"testedAdapters": {"name version", table("tested_adapters"), "name"},
		"require":        {"n field", unnest(table("rulebook"), "require", "field"), "n"},
		"lock":           {"n entry", unnest(table("rulebook"), "lock", "entry"), "n"},
		"allow":          {"rule_id project reason until_day owner approved_by review_by", allowRows("rulebook_allows"), "rule_id project"},
		"base locks":     {"other_rulebook entry", unnest(table("rulebook_bases"), "lock", "entry"), "other_rulebook entry"},
		"base require":   {"other_rulebook field", unnest(table("rulebook_bases"), "require", "field"), "other_rulebook field"},
		"base rules":     {"other_rulebook rule_id", unnest(table("rulebook_bases"), "require_rules", "rule_id"), "other_rulebook rule_id"},
		"base allows":    {"other_rulebook rule_id project reason until_day owner approved_by review_by", allowRows("rulebook_base_allows"), "other_rulebook rule_id project"},
		"handPresetTool": {"tool_id", where(table("tools"), func(row map[string]any) bool { return row["hand_written_presets"] == true }), "tool_id"},
		"toolParts":      {"tool_id part", unnest(table("tools"), "parts", "part"), "tool_id part"},
		"signs":          {"dimension_id tag_id pattern name", signs, "dimension_id tag_id matcher_id"},
		"dimensions":     {"dimension_id description when_missing", table("dimensions"), "dimension_id"},
		"values":         {"tag_id dimension_id description name", table("tags"), "position tag_id"},
		"implies":        {"tag_id related_tag_id", table("tag_relations"), "tag_id related_tag_id"},
		"ruleFile":       {"n dimension_id", unnest(table("rulebook"), "rule_file_dimensions", "dimension_id"), "n"},
		"places":         {"place_id shape line example exempts one own_groups", text(table("places"), "example exempts one own_groups"), "place_id"},
		"checkers":       {checkerColumns, checkers, "name"},
	}
}

func checkers(t fileRows) []map[string]any {
	var out []map[string]any
	for _, row := range t["checkers"] {
		row = maps.Clone(row)
		row["from_rulebook"] = row["from"]
		out = append(out, row)
	}
	return out
}

// fill gives each row that says nothing in a column the column's default, as
// the table declares it.
func (t fileRows) fill(defaults map[string]map[string]string) {
	for table, columns := range defaults {
		for column, written := range columns {
			var value any = strings.Trim(written, "'")
			if n, err := strconv.ParseInt(written, 10, 64); err == nil {
				value = n
			}
			for _, row := range t[table] {
				if row[column] == nil {
					row[column] = value
				}
			}
		}
	}
}

// standing is the store's view rule_standing (core/link) as far as the load
// asks it: each rule with its standing.
func (t fileRows) standing() []map[string]any {
	key := func(row map[string]any, column string) string {
		return fmt.Sprint(cell(row["rule_id"]), " ", cell(row[column]))
	}
	held := func(table, column string) map[string]bool {
		out := map[string]bool{}
		for _, row := range t[table] {
			out[key(row, column)] = true
		}
		return out
	}
	marks := marks{held("blocked_bindings", "n"), held("binding_proofs", "n"), held("example_pairs", "number"), key}
	var out []map[string]any
	for _, r := range t["rules"] {
		standing := r["status"]
		if standing != "proposed" && standing != "retired" {
			enforced, reviewed := marks.hold(r, t["bindings"])
			switch {
			case enforced:
				standing = "enforced"
			case reviewed:
				standing = "reviewed"
			case r["strength"] == "may":
				standing = "advisory"
			default:
				standing = "planned"
			}
		}
		out = append(out, map[string]any{"rule_id": r["rule_id"], "standing": standing})
	}
	return out
}

// marks are the bindings that are blocked or proven and the pairs that stand,
// each by its rule and number, as key writes them.
type marks struct {
	blocked, proven, pairs map[string]bool
	key                    func(row map[string]any, column string) string
}

// hold says whether a binding of rule r enforces it, and whether a reviewed one
// stands.
func (m marks) hold(r map[string]any, bindings []map[string]any) (enforced, reviewed bool) {
	for _, b := range bindings {
		if b["rule_id"] != r["rule_id"] || b["severity"] == "off" {
			continue
		}
		if rung, ok := cell(b["rung"]).(int64); ok && rung >= 6 {
			reviewed = reviewed || m.pairs[m.key(b, "pair")]
		} else if !m.blocked[m.key(b, "n")] && m.proven[m.key(b, "n")] {
			weak := b["severity"] == "warning" || b["severity"] == "info"
			enforced = enforced || !weak || r["status"] != "active" || r["strength"] != "must"
		}
	}
	return enforced, reviewed
}
