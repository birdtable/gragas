package proof

// agentItems is what a run writes of an agent's own work: labels, paths, digests, places in the order, words of the form
// and yes or no, and never the text of a ticket, a prompt, a diff or an answer. A place is left out for what was never
// read.
func agentItems() []itemRow {
	place := func() map[string]recordKey { return map[string]recordKey{"at": mayKey(wholeKey())} }
	lens := func() map[string]recordKey {
		return map[string]recordKey{"lens": labelKey(), "path": textKey(), "digest": digestKey()}
	}
	return []itemRow{
		{"instructions-read", true, "", "test", place()},
		{"ticket-read", true, "", "test", place()},
		{"anchor-read", true, "anchor", "test", map[string]recordKey{"anchor": labelKey(), "at": mayKey(wholeKey())}},
		{"first-change", true, "", "test", map[string]recordKey{"at": wholeKey()}},
		{"lens-prompt", true, "lens", "test", lens()},
		{"lens-bad", true, "lens", "test", lens()},
		{"lens-control", true, "lens", "test", lens()},
		{"lens-run", false, "", "test", map[string]recordKey{
			"lens": labelKey(), "over": wordKey(overBad, overControl), "verdict": wordKey("pass", "fail"),
			"named": mayKey(flagKey()),
		}},
		{"done-claim", true, "claim", "test", map[string]recordKey{"claim": labelKey()}},
		{"claim-artefact", false, "", "test", map[string]recordKey{
			"claim": labelKey(), "path": mayKey(textKey()), "digest": mayKey(digestKey()), "label": mayKey(labelKey()),
			"question": mayKey(labelKey()), "picture": flagKey(), "measured": mayKey(flagKey()),
		}},
	}
}
