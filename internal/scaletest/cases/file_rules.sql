SELECT fs.path, rs.rule_id, fs.scope_id
FROM file_scopes fs JOIN rule_scopes rs USING (scope_id)
WHERE NOT EXISTS (SELECT 1 FROM exemptions e WHERE e.rule_id = rs.rule_id AND (
  EXISTS (SELECT 1 FROM file_scopes x WHERE x.path = fs.path AND x.scope_id = e.scope_id)
  OR EXISTS (SELECT 1 FROM package_scopes x JOIN files f USING (package_id) WHERE f.path = fs.path AND x.scope_id = e.scope_id)))
ORDER BY ALL
