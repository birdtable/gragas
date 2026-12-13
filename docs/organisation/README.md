# The organisation's queries

Each `.sql` file here is one documented question over every project's `report.json`. A query reads one relation, `reports(project, body JSON)`, with DuckDB's JSON functions, and reads `report.json` by its published contract alone. No file here defines or restates a view; the ones a query joins (`rules_in_force`) are the shared views the store keeps.

## Making the relation

The relation is the only place a path appears. In your own `duckdb` shell, make it once from your projects' reports:

```sql
CREATE TABLE reports AS SELECT regexp_extract(filename, '([^/]+)/report\.json$', 1) AS project, json(content) AS body FROM read_text('projects/*/report.json');
```

Then run a query with `.read docs/organisation/<name>.sql`.

| File | Answers |
|---|---|
| `standing-by-project.sql` | how many rules stand at each standing, by project |
| `unheld-rules.sql` | the rules in force that a project does not hold |
| `drift-by-project.sql` | how many entries drifted from the release, by kind |
| `waivers-by-age.sql` | every project's waivers, oldest first |
