-- For each project, how many entries drifted from the release, by kind.
-- Reads the relation reports(project, body JSON), one row a project's report.json,
-- by its published contract (drift, kind) and nothing else.
SELECT
    r.project AS project,
    d.entry->>'kind' AS kind,
    count(*) AS entries
FROM reports AS r,
    unnest(from_json(r.body->'drift', '["JSON"]')) AS d(entry)
GROUP BY r.project, d.entry->>'kind'
ORDER BY r.project, kind;
