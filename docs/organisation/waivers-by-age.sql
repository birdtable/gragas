-- The waivers of every project, oldest first.
-- Parameter 1: the glob of the projects' report.json files.
-- Reads report.json by its published contract (waivers) and nothing else.
SELECT
    r.filename AS project,
    w.entry.rule AS rule,
    w.entry.slug AS slug,
    w.entry.age_days AS age_days,
    w.entry.expires AS expires
FROM read_json(?, filename = true) AS r,
    unnest(r.waivers) AS w(entry)
ORDER BY w.entry.age_days DESC, r.filename, w.entry.slug;
