-- The rules in force that a project's configuration does not hold.
-- Reads the relation reports(project, body JSON), one row a project's report.json.
-- A rule is in force by the shared view rules_in_force (the rulebook's own
-- reading: active and trial rules); the report says only what each project
-- observed. A project does not hold a rule observed "not held" (weakened) or
-- "excluded" (an overlay dropped it).
SELECT
    r.project AS project,
    p.entry->>'rule' AS rule,
    p.entry->>'standing' AS standing
FROM reports AS r,
    unnest(from_json(r.body->'sections', '["JSON"]')) AS s(section),
    unnest(from_json(s.section->'per_rule', '["JSON"]')) AS p(entry)
JOIN rules_in_force AS f ON f.rule_id = p.entry->>'rule'
WHERE p.entry->>'observation' IN ('not held', 'excluded')
ORDER BY r.project, rule;
