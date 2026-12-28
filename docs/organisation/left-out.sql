-- The rules each project leaves out with no last day, one row a project and
-- rule. No path is printed. Reads the relation project_holds(project, body
-- JSON), one row a project's .gragas/holds.json, by its member left_out. A
-- project whose file is of a contract before 3.2 gives no row, and that does
-- not say it leaves no rule out.
SELECT DISTINCT
    h.project AS project,
    l.entry->>'rule' AS rule
FROM project_holds AS h,
    unnest(from_json(h.body->'left_out', '["JSON"]')) AS l(entry)
ORDER BY h.project, rule;
