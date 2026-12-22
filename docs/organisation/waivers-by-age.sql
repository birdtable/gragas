-- The waivers of every project, oldest first.
-- Reads the relation reports(project, body JSON), one row a project's report.json,
-- by its published contract (waivers) and nothing else.
SELECT
    r.project AS project,
    w.entry->>'rule' AS rule,
    w.entry->>'slug' AS slug,
    (w.entry->>'age_days')::BIGINT AS age_days,
    w.entry->>'expires' AS expires
FROM reports AS r,
    unnest(from_json(r.body->'waivers', '["JSON"]')) AS w(entry)
ORDER BY age_days DESC, r.project, slug;
