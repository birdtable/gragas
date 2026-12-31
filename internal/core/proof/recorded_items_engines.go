package proof

// engineItems is what a run writes of a suite run on each engine of a port, and of how long a blocked migration waited.
func engineItems() []itemRow {
	return []itemRow{
		{"port-engines", true, "", "test", map[string]recordKey{"engines": setKey()}},
		{"engine-run", false, "engine", "test", map[string]recordKey{
			"engine": textKey(), "version": wholeKey(), "floor": wholeKey(), "known_bad": flagKey(),
			"tests": wholeKey(), "failed": wholeKey(),
		}},
		{"blocked-wait", true, "", "test", map[string]recordKey{"waited_ms": wholeKey()}},
	}
}
