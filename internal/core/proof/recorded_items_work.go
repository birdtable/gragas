package proof

// workItems is what a run writes of how work is given out, reviewed and shared: names, counts, digests and yes or no,
// and never the text of a ticket, a session or a person.
func workItems() []itemRow {
	return []itemRow{
		// The guards an agent works under: each part of the set, the machine's file beside its template, and whether a
		// decision holds the permission mode.
		{"guard", true, "part", "test", map[string]recordKey{"part": labelKey(), "applied": flagKey()}},
		{"managed", true, "", "test", map[string]recordKey{"template": digestKey(), "found": digestKey()}},
		{"mode", true, "", "test", map[string]recordKey{"decided": flagKey()}},
		// How many writes the trace of the work saw.
		{"traced", true, "", "", map[string]recordKey{"writes": wholeKey()}},
		{"area", true, "name", "land", map[string]recordKey{"name": labelKey(), "protected": flagKey()}},
		{"anchor", false, "", "test", map[string]recordKey{
			"kind":     wordKey("file", "command", "symbol", "rule", "decision", "gate"),
			"resolved": flagKey(), "new": flagKey(),
		}},
		{"blockers", true, "", "test", map[string]recordKey{"open": wholeKey()}},
		{"fault", false, "", "test", map[string]recordKey{
			"check": mayKey(textKey()), "with_plant": wordKey("pass", "fail", "not-run"),
		}},
		{"step", true, "name", "test", map[string]recordKey{
			"name": labelKey(), "copies": wholeKey(), "ratchet": wholeKey(), "repositories": wholeKey(), "shared": flagKey(),
		}},
		{"moved", true, "", "land", map[string]recordKey{"to": textKey(), "at": momentKey()}},
		{"consumer", false, "", "", map[string]recordKey{
			"migration": labelKey(), "deadline": dateKey(), "old": flagKey(), "result": wordKey("pass", "fail", "cancelled"),
		}},
		// Two members of one group carry one tag, written without the folder a nested module's tag begins with.
		{"member", false, "", "release", map[string]recordKey{"group": labelKey(), "tag": filledKey()}},
	}
}

// reviewKeys is what a review says. All but the first four may be left out, and the judge of a land's reviews asks for
// them.
func reviewKeys() map[string]recordKey {
	return map[string]recordKey{
		"by": textKey(), "head": textKey(), "word": textKey(), "paths": listKey(),
		"areas": mayKey(listKey()), "same_session": mayKey(flagKey()), "same_family": mayKey(flagKey()),
		"counts": mayKey(wordKey("same", "differ")), "finding": mayKey(flagKey()),
	}
}
