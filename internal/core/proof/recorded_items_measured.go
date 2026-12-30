package proof

// measuredItems is what a run writes of a suite behind a linked temp folder, of the runs a time limit was held on and
// of what a tracer saw each test touch.
func measuredItems() []itemRow {
	return []itemRow{
		{"linked-run", true, "", "test", map[string]recordKey{"linked": flagKey(), "tests": wholeKey(), "exit": wholeKey()}},
		{"time-limits", true, "", "test", map[string]recordKey{"limits": setKey()}},
		{"time-limit", true, "limit", "test", map[string]recordKey{
			"limit": textKey(), "kind": wordKey("percent", "seconds"), "of": wordKey("increase", "head"),
			"value": wholeKey(), "verdict": wordKey("within", "over"),
		}},
		{"timed-run", false, "", "test", map[string]recordKey{
			"limit": textKey(), "side": wordKey("base", "head"), "ms": wholeKey(), "machine": textKey(), "window": textKey(),
		}},
		{"sized-tests", true, "", "test", map[string]recordKey{"tests": wholeKey(), "tracer": textKey()}},
		{"sized-test", true, "test", "test", map[string]recordKey{
			"test": textKey(), "class": wordKey("small", "medium", "large", "none"),
			"network": wholeKey(), "disk": wholeKey(), "clock": wholeKey(),
		}},
		{"size-plant", true, "", "test", map[string]recordKey{"network": wholeKey(), "disk": wholeKey(), "clock": wholeKey()}},
	}
}
