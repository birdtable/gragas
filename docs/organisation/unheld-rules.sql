-- The rules in force that a project's configuration does not hold.
-- Parameter 1: the glob of the projects' report.json files.
-- A rule is in force by the shared view rules_in_force (the rulebook's own
-- reading: active and trial rules); the report says only what each project
-- observed. A rule whose observation is "not held" is a weakened rule.
SELECT
    r.filename AS project,
    p.entry.rule AS rule,
    p.entry.standing AS standing
FROM read_json(?, filename = true) AS r,
    unnest(r.sections) AS s(section),
    unnest(s.section.per_rule) AS p(entry)
JOIN rules_in_force AS f ON f.rule_id = p.entry.rule
WHERE p.entry.observation = 'not held'
ORDER BY r.filename, p.entry.rule;
