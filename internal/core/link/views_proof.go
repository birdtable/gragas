package link

// ProvenQuery gives the bindings the proof cells prove, as SQL that the store
// and the explorer can both run: the rows StandingFacts takes as proven from
// proof.Truths. It reads bindings, tested_tools and proof_cells(rule_id,
// tool_id, target, entry, tool_version, rung, result), where the first four
// name the binding a cell's text matched, and are empty for a cell that
// matched none. A cell that states no rung is at rung 0.
// A binding is proven when some cell passes and each is at its rung and passes
// or is reviewed. Below rung 6, where the rulebook names the tools it was
// tested with, its tool is one of them and each tested version of that tool has
// a cell, save one on a check taken from a base. A binding that gragas computes is never proven, since no pair of it is
// run: that is one of the tool gragas below rung 6 that no recorded run shows
// (proof.IsRecorded).
const ProvenQuery = `SELECT b.rule_id, b.n
FROM bindings b
JOIN proof_cells c ON c.rule_id = b.rule_id AND c.tool_id = b.tool_id
  AND c.target = b.target AND c.entry = b.entry
WHERE NOT (b.rung < 6 AND EXISTS (SELECT 1 FROM tested_tools)
  AND NOT (EXISTS (SELECT 1 FROM rulebook_bases)
    AND EXISTS (SELECT 1 FROM checkers k WHERE k.name = b.checker AND k."from" IS NOT NULL))
  AND (NOT EXISTS (SELECT 1 FROM tested_tools t WHERE t.tool_id = b.tool_id)
    OR EXISTS (SELECT 1 FROM tested_tools t WHERE t.tool_id = b.tool_id
      AND NOT EXISTS (SELECT 1 FROM proof_cells m
        WHERE m.rule_id = b.rule_id AND m.tool_id = b.tool_id AND m.target = b.target
        AND m.entry = b.entry AND m.tool_version = t.version))))
  AND NOT (b.tool_id = 'gragas' AND b.rung < 6 AND NOT (b.rung = 0 AND b.entry LIKE 'record-%'))
GROUP BY b.rule_id, b.n
HAVING bool_and(coalesce(c.rung, 0) = b.rung AND c.result IN ('pass', 'reviewed')) AND bool_or(c.result = 'pass')
ORDER BY b.rule_id, b.n`
