package proof

// landedItems is what a run writes of what a land stands on: its rebases, its scans, its server, its named checks and
// what its change is for. Names, counts, digests and yes or no: never a ticket's text, a finding's or a person's name.
func landedItems() []itemRow {
	verdict := func() recordKey { return wordKey("pass", "fail", "not-run") }
	return []itemRow{
		// The id of the patch as it lands and of the one that was judged, and whether it was judged again.
		{"rebased", true, "change", "land", map[string]recordKey{
			"change": textKey(), "patch": labelKey(), "judged": labelKey(), "again": flagKey(),
		}},
		// A managed file edited by hand: the check before the edit, with it, and with the file put back.
		{"managed-edit", true, "file", "test", map[string]recordKey{
			"file": filledKey(), "before": verdict(), "edited": verdict(), "restored": verdict(), "named": listKey(),
		}},
		// A scan of an artifact: whether its text was read, and how many findings that text names.
		{"scan", false, "", "", map[string]recordKey{"artifact": filledKey(), "read": flagKey(), "named": wholeKey()}},
		// The web paths a land touches, none where it touches none.
		{"touched", true, "", "land", map[string]recordKey{"web": listKey()}},
		// The build that was made and the one that answered the journeys.
		{"served", false, "", "land", map[string]recordKey{
			"tree": textKey(), "built": textKey(), "build": textKey(), "journeys": wholeKey(),
		}},
		{"named-check", false, "", "land", map[string]recordKey{"check": filledKey(), "tests": wholeKey(), "kept": flagKey()}},
		// Whether a reviewer was given what the change is for, in more than its title, and its tests first.
		{"purpose", false, "", "land", map[string]recordKey{
			"given": flagKey(), "is_title": flagKey(), "tree": textKey(), "verdict_tree": textKey(), "tests_first": flagKey(),
		}},
	}
}
