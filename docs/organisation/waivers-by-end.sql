-- The live waivers of every project, the nearest end first. No path is printed.
-- Reads the relation project_holds(project, body JSON), one row a project's
-- .gragas/holds.json, by its member waivers.
SELECT
    h.project AS project,
    w.entry->>'rule' AS rule,
    w.entry->>'until' AS until
FROM project_holds AS h,
    unnest(from_json(h.body->'waivers', '["JSON"]')) AS w(entry)
ORDER BY until, h.project, rule;
