-- For each project, how many rules stand at each standing.
-- Parameter 1: the glob of the projects' report.json files.
-- Reads report.json by its published contract (sections, per_rule, standing)
-- and nothing else; the project is named by its report's path.
SELECT
    r.filename AS project,
    p.entry.standing AS standing,
    count(*) AS rules
FROM read_json(?, filename = true) AS r,
    unnest(r.sections) AS s(section),
    unnest(s.section.per_rule) AS p(entry)
GROUP BY r.filename, p.entry.standing
ORDER BY r.filename, p.entry.standing;
