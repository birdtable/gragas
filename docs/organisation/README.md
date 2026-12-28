---
type: reference
status: current
as-of: 2026-12-24
for: The questions an organisation asks over how far its projects hold their rules
---
# The organisation's queries

Each `.sql` file here is one documented question over every project's `.gragas/holds.json`, which a check in the project writes. A query reads one relation, `project_holds(project, body JSON)`, with DuckDB's JSON functions, and reads the file by its published contract alone. No file here defines or restates a view; the ones a query joins (`rules_in_force`) are the shared views the store keeps.

## Making project_holds.jsonl

The relation is the published `project_holds` table, one row a project, in the file `project_holds.jsonl` of a rulebook folder. Git ignores `.gragas/holds.json`, so an organisation collects it from each project's CI run, into one folder a project, named for the project. Whoever collects the file gets the paths of the project's waivers and of the configs it was judged over, and the values the project gave its places, in its own words. The queries here print no path and no place's value.

This one line, run in your own `duckdb` shell over those folders, is the only place a path appears:

```sql
COPY (SELECT regexp_extract(filename, '([^/]+)/\.gragas/holds\.json$', 1) AS project, json(content) AS body FROM read_text('*/.gragas/holds.json')) TO 'project_holds.jsonl' (FORMAT json);
```

A project with no file here was not counted, and no answer speaks of it.

A query runs where the store has loaded that rulebook folder, as `.read docs/organisation/<name>.sql`; a plain `duckdb` shell has neither `project_holds` nor `rules_in_force`.

| File | Answers |
|---|---|
| `left-out.sql` | the rules each project leaves out with no last day, in the whole project or at a path; a file of a contract before 3.2 gives no row, which does not say its project leaves none out |
| `unheld-rules.sql` | the rules in force that no tool and no reader holds in a project, with why; a rule held in part is not among them, nor is a rule of a parent or an imported rulebook, one that an overlay dropped included; `unjudged` in the project's holds file tells of the parents' and imports' rules that the check did not judge |
| `waivers-by-end.sql` | every project's live waivers of the pinned rulebook's own rules, the nearest end first |
