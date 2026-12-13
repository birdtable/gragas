-- For each project, how many entries drifted from the release, by kind.
-- Parameter 1: the glob of the projects' report.json files.
-- Reads report.json by its published contract (drift, kind) and nothing else.
SELECT
    r.filename AS project,
    d.entry.kind AS kind,
    count(*) AS entries
FROM read_json(?, filename = true) AS r,
    unnest(r.drift) AS d(entry)
GROUP BY r.filename, d.entry.kind
ORDER BY r.filename, d.entry.kind;
