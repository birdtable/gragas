package proof

// mustItems is what a run writes of a replaced check, of a module's own suite, of a new test, of the fixtures, of the
// time each tier took, of the report on the tests and of a lint of one edit.
func mustItems() []itemRow {
	return []itemRow{
		// A rule of the old check that neither moved to another nor was dropped is a fault, so both may be left out.
		{"old-rule", true, "id", "test", map[string]recordKey{
			"id": textKey(), "to": mayKey(textKey()), "dropped": mayKey(textKey()),
		}},
		{"parity-plant", true, "rule plant", "test", map[string]recordKey{
			"rule": textKey(), "plant": textKey(), "old": flagKey(), "new": flagKey(),
		}},
		{"suite-module", true, "module", "test", map[string]recordKey{
			"module": textKey(), "allowed": setKey(), "reached": setKey(), "owns": setKey(), "writes": setKey(),
		}},
		{"suite-emptied", true, "module", "test", map[string]recordKey{
			"module": textKey(), "full": wordKey("pass", "fail"), "emptied": wordKey("pass", "fail"),
		}},
		{"admission", true, "", "test", map[string]recordKey{"tests": setKey()}},
		// A step stands once for a test, and shuffle once for each seed: the judge holds the others to once.
		{"ladder-step", true, "test step seed", "test", map[string]recordKey{
			"test": textKey(), "step": wordKey(ladderSteps()...), "seed": mayKey(wholeKey()),
			"result": wordKey("pass", "fail", "none"),
		}},
		{"fixture-set", true, "", "test", map[string]recordKey{"members": wholeKey(), "platforms": setKey()}},
		{"golden", true, "path", "test", map[string]recordKey{
			"path": textKey(), "digest": digestKey(), "now": digestKey(), "used": flagKey(),
		}},
		{"sampled-member", true, "type member", "test", map[string]recordKey{
			"type": textKey(), "member": textKey(), "sampled": flagKey(),
		}},
		{"platform-set", true, "platform", "test", map[string]recordKey{
			"platform": textKey(), "digest": mayKey(digestKey()), "now": mayKey(digestKey()),
		}},
		{"changed-answer", true, "answer", "test", map[string]recordKey{"answer": textKey(), "tests": wordKey("pass", "fail")}},
		{"tier-time", true, "tier by", "test", map[string]recordKey{
			"tier": textKey(), "millis": mayKey(wholeKey()), "load": mayKey(wholeKey()), "cpu_millis": mayKey(wholeKey()),
			"by": wordKey("run", "release", "timer"),
		}},
		{"measured-release", true, "tag", "test", map[string]recordKey{"tag": textKey(), "measured": flagKey()}},
		{"test-report", true, "", "test", map[string]recordKey{
			"window_days": wholeKey(), "levels": setKey(), "candidates": wholeKey(), "deleted": wholeKey(),
		}},
		{"level-share", true, "level", "test", map[string]recordKey{"level": textKey(), "code": wholeKey(), "tests": wholeKey()}},
		{"deletion-candidate", true, "test", "test", map[string]recordKey{
			"test": textKey(), "why": mayKey(wordKey("no-failure", "same-coverage", "stronger-test")),
		}},
		{"deleted-test", true, "test", "test", map[string]recordKey{
			"test": textKey(), "commit": textKey(), "reason": mayKey(textKey()),
		}},
		{"edit-lint", true, "file engine", "test", map[string]recordKey{
			"file": textKey(), "engine": textKey(), "slow-start": flagKey(), "warm": flagKey(), "typed": flagKey(),
			"millis": wholeKey(),
		}},
	}
}

// setKey is a list of texts, none twice.
func setKey() recordKey { return recordKey{kind: listKind, form: &valueForm{}} }

// ladderSteps is the steps a new test is taken through, in their order.
func ladderSteps() []string {
	return []string{"build", "file-order", "shuffle", "break", "budget", "repeat"}
}
