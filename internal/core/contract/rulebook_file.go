package contract

import (
	"slices"
	"strings"

	"github.com/birdtable/go-sql/ddl"

	"github.com/birdtable/gragas/internal/port"
)

// rulebookLists are the keys of rulebook.json that hold lists and objects.
func rulebookLists() []string {
	return []string{"owners", "base", "bases", "skip", "level", "change", "tested_tools", "tested_plugins", "tested_adapters", "checker_modules", "guides", "layers", "parts", "waivers"}
}

// checkerModuleChecks judge the list checker_modules, the module each Go
// checker of a release is run from. No table is filled from it yet, so they
// are all that reads it: an item they let through is one a reader can take
// whole.
func checkerModuleChecks() []port.TableCheck {
	const items = "(SELECT unnest(from_json(checker_modules, '[\"json\"]')) AS v FROM rulebook_file)"
	// one row each module an item requires, with the item's checker
	const required = "(SELECT unnest(from_json(v->'$.requires', '[\"json\"]')) AS r, v->>'$.checker' AS c FROM " + items + ")"
	return []port.TableCheck{
		{
			Name:    "a module a row of checker_modules requires holds module, version and sum and no more",
			Comment: "A key the load does not read would be lost without a word.",
			Query:   "SELECT k FROM (SELECT unnest(json_keys(r)) AS k FROM " + required + ") WHERE k NOT IN ('module', 'version', 'sum') ORDER BY k;",
		},
		{
			Name:    "a module a row of checker_modules requires leaves none of module, version and sum out",
			Comment: "A checker is built from these too, so a project's go.sum is held to each sum.",
			Query: "SELECT c FROM " + required + " WHERE coalesce(r->>'$.module', '') = '' OR coalesce(r->>'$.version', '') = ''" +
				" OR coalesce(r->>'$.sum', '') = '' ORDER BY c;",
		},
		{
			Name:    "a row of checker_modules requires a module once",
			Comment: "Of two sums for one module, neither is the one the checker was built with.",
			Query:   "SELECT r->>'$.module' AS m FROM " + required + " WHERE r->>'$.module' IS NOT NULL GROUP BY c, m HAVING count(*) > 1 ORDER BY m;",
		},
		{
			Name:    "a row of checker_modules holds checker, module, version, sum and requires and no more",
			Comment: "A key the load does not read would be lost without a word.",
			Query: "SELECT k FROM (SELECT unnest(json_keys(v)) AS k FROM " + items +
				") WHERE k NOT IN ('checker', 'module', 'version', 'sum', 'requires') ORDER BY k;",
		},
		{
			Name:    "a row of checker_modules leaves none of checker, module, version, sum and requires out",
			Comment: "A module not named whole cannot be held against a project's own.",
			Query: "SELECT coalesce(v->>'$.checker', '') AS c FROM " + items +
				" WHERE coalesce(v->>'$.checker', '') = '' OR coalesce(v->>'$.module', '') = '' OR coalesce(v->>'$.version', '') = ''" +
				" OR coalesce(v->>'$.sum', '') = '' OR coalesce(json_type(v->'$.requires'), '') <> 'ARRAY' ORDER BY c;",
		},
		{
			Name:    "a row of checker_modules names a checker checkers.jsonl holds",
			Comment: "A module of no checker is one nothing would run.",
			Query:   "SELECT v->>'$.checker' AS c FROM " + items + " WHERE v->>'$.checker' NOT IN (SELECT name FROM checkers) ORDER BY c;",
		},
		{
			Name:    "checker_modules holds one row for a checker",
			Comment: "Of two modules for one checker, neither is the one the release was made with.",
			Query:   "SELECT v->>'$.checker' AS c FROM " + items + " WHERE v->>'$.checker' IS NOT NULL GROUP BY c HAVING count(*) > 1 ORDER BY c;",
		},
	}
}

// RulebookFile is the table rulebook.json is read into, one row: a column for
// each column of rulebook under its own name, and one for each list. It is not
// published: FillRulebookFile writes the published tables from it.
func RulebookFile() ddl.Table {
	columns := rulebookKeys()
	for _, name := range rulebookLists() {
		columns = append(columns, ddl.Column{Name: name, Type: ddl.JSON, Nullable: true})
	}
	return ddl.Table{Name: "rulebook_file", Comment: "rulebook.json as it is written", Columns: columns, PrimaryKey: []string{"name"}}
}

// rulebookKeys are the columns of rulebook that rulebook.json writes. A key
// left out is null here, and rulebook says which may be.
func rulebookKeys() []ddl.Column {
	var out []ddl.Column
	for _, c := range rulebook().Columns {
		if c.Name == "only_row" {
			continue
		}
		out = append(out, ddl.Column{Name: c.Name, Type: c.Type, Nullable: c.Name != "name"})
	}
	return out
}

// RulebookRequired are the keys rulebook.json cannot leave out: those whose
// column of rulebook holds no null.
func RulebookRequired() []string {
	var out []string
	for _, c := range rulebook().Columns {
		if c.Name != "only_row" && !c.Nullable {
			out = append(out, c.Name)
		}
	}
	return out
}

// RulebookFileChecks refuse a key too many in a row of what a rulebook was
// tested on: a fill takes the two keys it knows and would drop the rest. A row
// short of one is refused by the column it leaves empty.
func RulebookFileChecks() []port.TableCheck {
	var out []port.TableCheck
	for _, l := range []struct{ list, id string }{{"tested_tools", "tool_id"}, {"tested_plugins", "name"}, {"tested_adapters", "name"}} {
		out = append(out, port.TableCheck{
			Name:    "a row of " + l.list + " holds " + l.id + " and version and no more",
			Comment: "A key the load does not read would be lost without a word, and dropped by the next release.",
			Query: "SELECT k FROM (SELECT unnest(json_keys(v)) AS k FROM (SELECT unnest(from_json(" + l.list +
				", '[\"json\"]')) AS v FROM rulebook_file)) WHERE k NOT IN ('" + l.id + "', 'version') ORDER BY k;",
		})
	}
	out = append(out, baseChecks()...)
	out = append(out, checkerModuleChecks()...)
	return append(out, requireChecks()...)
}

// baseChecks judge base: its keys and the type of each, take's aside, which is
// read as a line.
func baseChecks() []port.TableCheck {
	const publishers = "base->'$.publishers'"
	return []port.TableCheck{
		{
			Name:    "base holds name, version, source, fingerprint, publishers and take, and no more",
			Comment: "A key the load does not read would be lost without a word, and another reader could take it for one it does.",
			Query: "SELECT k FROM (SELECT unnest(json_keys(base)) AS k FROM rulebook_file WHERE base IS NOT NULL)" +
				" WHERE k NOT IN ('name', 'version', 'source', 'fingerprint', 'publishers', 'take') ORDER BY k;",
		},
		{
			Name:    "name, version, source and fingerprint in base are text",
			Comment: "A value of another type is read as text here and as nothing elsewhere.",
			Query: "SELECT k FROM (SELECT unnest(['name', 'version', 'source', 'fingerprint']) AS k, base FROM rulebook_file WHERE base IS NOT NULL)" +
				" WHERE json_type(base, '$.' || k) <> 'VARCHAR' ORDER BY k;",
		},
		{
			Name:    "publishers in base is a list of text",
			Comment: "A publisher is said yes to by name.",
			Query: "SELECT 'publishers' FROM rulebook_file WHERE json_type(" + publishers + ") <> 'ARRAY'" +
				" UNION ALL SELECT 'publishers' FROM (SELECT unnest(from_json(" + publishers + ", '[\"json\"]')) AS v FROM rulebook_file" +
				" WHERE json_type(" + publishers + ") = 'ARRAY') WHERE json_type(v) <> 'VARCHAR';",
		},
	}
}

// requireChecks judge the list require, the fields the rulebook asks of a
// project's lines.
func requireChecks() []port.TableCheck {
	const items = "(SELECT unnest(require) AS f FROM rulebook_file)"
	return []port.TableCheck{
		{
			Name:    "a row of require is one of reason, owner, approved_by and review_by",
			Comment: "No line holds another field, so a rulebook that asked for one could never be met.",
			Query:   "SELECT f FROM " + items + " WHERE f IS NULL OR f NOT IN ('reason', 'owner', 'approved_by', 'review_by') ORDER BY f;",
		},
		{
			Name:    "require names a field once",
			Comment: "A field named twice is a list nobody read.",
			Query:   "SELECT f FROM " + items + " GROUP BY f HAVING count(*) > 1 ORDER BY f;",
		},
		{
			Name:    "require names a field where rulebook.json writes it",
			Comment: "An empty list asks for nothing and reads as if it asked: leave the key out.",
			Query:   "SELECT name FROM rulebook_file WHERE require IS NOT NULL AND len(require) = 0;",
		},
	}
}

// GuideFiles is the table the guides are read into, one row a part's guide.md,
// whole.
func GuideFiles() ddl.Table {
	return ddl.Table{
		Name:    "guide_files",
		Comment: "a part's guide as its file holds it",
		Columns: []ddl.Column{
			{Name: "part", Type: ddl.Text, Comment: "the part's short name"},
			{Name: "body", Type: ddl.Text, Comment: "the whole file"},
		},
		PrimaryKey: []string{"part"},
	}
}

// FillRulebookFile is the statements that write the rulebook's own tables from
// rulebook_file, and its guides from guide_files, under the same limits as
// FillRuleLines. A guide is a section at each heading of one or two marks that
// no fence holds: its heading is that line, its body what follows it.
func FillRulebookFile() []string {
	var names []string
	for _, c := range rulebookKeys() {
		names = append(names, c.Name)
	}
	columns := strings.Join(names, ", ")
	// each is one row an element of the list in column
	each := func(column string) string {
		return "(SELECT unnest(from_json(" + column + ", '[\"json\"]')) AS v FROM rulebook_file)"
	}
	out := []string{
		"INSERT INTO rulebook (" + columns + ") SELECT " + columns + " FROM rulebook_file",
		"INSERT INTO rulebook_owners (owner_id, checker_publishers) SELECT v->>'$.owner_id', CAST(v->>'$.checker_publishers' AS BOOLEAN) FROM " + each("owners"),
		"INSERT INTO rulebook_base (other_rulebook, version, source, fingerprint, publishers) SELECT base->>'$.name', base->>'$.version', base->>'$.source', base->>'$.fingerprint', coalesce(from_json(base->'$.publishers', '[\"VARCHAR\"]'), []) FROM rulebook_file WHERE base IS NOT NULL",
		"INSERT INTO rulebook_bases (other_rulebook, version, fingerprint) SELECT v->>'$.name', v->>'$.version', v->>'$.fingerprint' FROM " + each("bases"),
		"INSERT INTO tested_tools (tool_id, version) SELECT v->>'$.tool_id', v->>'$.version' FROM " + each("tested_tools"),
		"INSERT INTO tested_plugins (name, version) SELECT v->>'$.name', v->>'$.version' FROM " + each("tested_plugins"),
		"INSERT INTO tested_adapters (name, version) SELECT v->>'$.name', v->>'$.version' FROM " + each("tested_adapters"),
		"INSERT INTO documents (document_id, source_id, title) SELECT v->>'$.part', v->>'$.source_id', v->>'$.title' FROM " + each("guides"),
		"INSERT INTO document_tags (document_id, tag_id) SELECT v->>'$.part', unnest(from_json(v->'$.tags', '[\"VARCHAR\"]')) FROM " + each("guides"),
		guideSections,
	}
	return slices.Clip(out)
}

// guideSections splits each guide at its headings. A fence line turns what
// follows into code until the next one, so a mark there starts no section.
const guideSections = `INSERT INTO document_sections (document_id, n, heading, body)
WITH split AS (SELECT part, string_split(regexp_replace(body, '\n$', ''), chr(10)) AS l FROM guide_files),
lines AS (SELECT part, unnest(l) AS line, generate_subscripts(l, 1) AS i FROM split),
fenced AS (SELECT part, line, i, count(*) FILTER (starts_with(line, '` + "```" + `')) OVER (PARTITION BY part ORDER BY i) AS fences FROM lines),
heads AS (SELECT part, line, i, fences % 2 = 0 AND regexp_matches(line, '^##? ') AS head FROM fenced),
sections AS (SELECT part, line, i, head, count(*) FILTER (head) OVER (PARTITION BY part ORDER BY i) AS n FROM heads)
SELECT part, n, regexp_replace(max(line) FILTER (head), '^##? +', ''), coalesce(string_agg(line, chr(10) ORDER BY i) FILTER (NOT head), '') || chr(10)
FROM sections WHERE n > 0 GROUP BY part, n`

// Checkers is the table of checkers.jsonl, a row each folder of checkers/. A
// rulebook's repository writes no digest: its release does, from the files.
func Checkers() ddl.Table {
	return ddl.Table{
		Name:    "checkers",
		Comment: "checkers are the checkers the rulebook holds the code of.",
		Columns: []ddl.Column{
			// the name becomes a folder's, so it is held to a slug before any use
			{Name: "name", Type: ddl.Text, Check: "regexp_full_match(name, '[a-z0-9][a-z0-9-]*')", Comment: "the checker's name, its folder under checkers/"},
			required("tool", "the tool that runs it"),
			required("publisher", "who the checker is published by"),
			{Name: "from", Type: ddl.Text, Nullable: true, Check: `"from" <> ''`, Comment: "the rulebook it is taken from, null for the rulebook's own"},
			required("licence", "the licence it is held under"),
			{Name: "tests", Type: ddl.Text, Nullable: true, Comment: "the checker's tests, a path below its folder; a release refuses a row without them"},
			optional("digest", "the digest of the files in its folder, which a release gives"),
		},
		PrimaryKey: []string{"name"},
	}
}
