SELECT fs.path, rs.rule_id, fs.scope_id
FROM file_scopes fs JOIN rule_scopes rs USING (scope_id)
WHERE NOT EXISTS (SELECT 1 FROM exemptions e JOIN exemption_scopes x USING (scope_id) JOIN files f USING (package_id)
  WHERE e.rule_id = rs.rule_id AND f.path = fs.path)
ORDER BY ALL
