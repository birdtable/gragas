-- The rules in force that a project leaves open: no tool and no reader holds
-- them. A rule held in part is not listed.
-- Reads the relation project_holds(project, body JSON), one row a project's
-- .gragas/holds.json, by its member holds.open.
-- A rule is in force by the shared view rules_in_force (the rulebook's own
-- reading: active and trial rules).
SELECT
    h.project AS project,
    p.entry->>'rule' AS rule,
    p.entry->>'why' AS why
FROM project_holds AS h,
    unnest(from_json(h.body->'holds'->'open', '["JSON"]')) AS p(entry)
JOIN rules_in_force AS f ON f.rule_id = p.entry->>'rule'
ORDER BY h.project, rule;
