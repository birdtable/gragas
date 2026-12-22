-- For each project, how many rules stand at each standing.
-- Reads the relation reports(project, body JSON), one row a project's report.json,
-- by its published contract (sections, per_rule, standing) and nothing else.
SELECT
    r.project AS project,
    p.entry->>'standing' AS standing,
    count(*) AS rules
FROM reports AS r,
    unnest(from_json(r.body->'sections', '["JSON"]')) AS s(section),
    unnest(from_json(s.section->'per_rule', '["JSON"]')) AS p(entry)
GROUP BY r.project, p.entry->>'standing'
ORDER BY r.project, standing;
