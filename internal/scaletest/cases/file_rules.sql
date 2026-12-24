SELECT f.path, a.rule_id, s.scope_id
FROM files f JOIN rule_answers a USING (package_id) JOIN rules r USING (rule_id) LEFT JOIN rule_scopes s USING (rule_id)
WHERE a.verdict = 'applies' AND r.status = 'active'
  AND f.path IN (SELECT m.path FROM files m WHERE NOT EXISTS (SELECT 1 FROM rule_globs g WHERE g.package_id = a.package_id AND g.rule_id = a.rule_id AND NOT g.is_exemption)
    UNION ALL SELECT m.path FROM rule_globs g JOIN glob_files m USING (pattern) WHERE g.package_id = a.package_id AND g.rule_id = a.rule_id AND NOT g.is_exemption)
  AND f.path NOT IN (SELECT m.path FROM rule_globs g JOIN glob_files m USING (pattern) WHERE g.package_id = a.package_id AND g.rule_id = a.rule_id AND g.is_exemption)
ORDER BY ALL
