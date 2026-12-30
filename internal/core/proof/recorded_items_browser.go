package proof

// browserItems is the items a run in a browser writes.
func browserItems() []itemRow {
	return []itemRow{
		{"page-state", false, "", "test", map[string]recordKey{"page": textKey(), "state": textKey()}},
		{"target-look", false, "", "test", viewKeys("targets", "under_24", "under_44")},
		{"spacing-look", false, "", "test", viewKeys("boxes", "cut")},
		{"viewport-meta", false, "", "test", map[string]recordKey{
			"page": textKey(), "scalable": flagKey(), "max_scale_percent": wholeKey(),
		}},
		{"route-change", false, "", "test", map[string]recordKey{
			"journey": textKey(), "title_changed": flagKey(), "focus": wordKey("heading", "main", "other"),
		}},
		{"design-list", true, "", "test", map[string]recordKey{"path": textKey(), "file": digestKey()}},
		// A part names the width, the height or both.
		{"design-part", false, "", "test", map[string]recordKey{
			"part": textKey(), "width": mayKey(wholeKey()), "height": mayKey(wholeKey()),
		}},
		{"part-look", false, "", "test", map[string]recordKey{
			"part": textKey(), "found": wholeKey(), "width": wholeKey(), "height": wholeKey(),
		}},
	}
}

// viewKeys is the keys of one look at a page in a state, at a width, in a theme, with a pointer: the view's own and
// the numbers counted there.
func viewKeys(counts ...string) map[string]recordKey {
	keys := map[string]recordKey{
		"page": textKey(), "state": textKey(), "width": wholeKey(), "theme": wordKey("light", "dark"),
		"pointer": wordKey("fine", "coarse"),
	}
	for _, c := range counts {
		keys[c] = wholeKey()
	}
	return keys
}
