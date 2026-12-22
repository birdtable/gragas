---
type: reference
status: current
as-of: 2026-12-22
for: The questions an organisation asks over its projects' reports
---
# The organisation's queries

Each `.sql` file here is one documented question over every project's `report.json`. A query reads one relation, `reports(project, body JSON)`, with DuckDB's JSON functions, and reads `report.json` by its published contract alone. No file here defines or restates a view; the ones a query joins (`rules_in_force`) are the shared views the store keeps.

## Making reports.jsonl

The relation is the published `reports` table, one row a project, in the file `reports.jsonl` of a rulebook folder. This one line, run in your own `duckdb` shell, is the only place a path appears. It writes the file from your projects' reports, each project named by its folder:

```sql
COPY (SELECT regexp_extract(filename, '([^/]+)/report\.json$', 1) AS project, json(content) AS body FROM read_text('*/report.json')) TO 'reports.jsonl' (FORMAT json);
```

A query runs where the store has loaded that rulebook folder, as `.read docs/organisation/<name>.sql`; a plain `duckdb` shell has neither `reports` nor `rules_in_force`.

| File | Answers |
|---|---|
| `standing-by-project.sql` | how many rules stand at each standing, by project |
| `unheld-rules.sql` | the rules in force that a project does not hold |
| `drift-by-project.sql` | how many entries drifted from the release, by kind |
| `waivers-by-age.sql` | every project's waivers, oldest first |
