package proof

// liveItems is what a run in a browser writes of the views that update by themselves, beside the list of them.
func liveItems() []itemRow {
	view := func(name string, keys map[string]recordKey) itemRow {
		keys["view"] = textKey()
		return itemRow{name, true, "view", "test", keys}
	}
	return []itemRow{
		view("stream-look", map[string]recordKey{
			"body_ignored": flagKey(), "reads_after_missed": wholeKey(), "polls_after_drop": wholeKey(),
			"polls_never_open": wholeKey(),
		}),
		{"reconnect-try", false, "", "test", map[string]recordKey{
			"view": textKey(), "client": wholeKey(), "attempt": wholeKey(), "wait_millis": wholeKey(),
		}},
		view("hidden-look", map[string]recordKey{
			"hidden_millis": wholeKey(), "seen_visible": wholeKey(), "seen_hidden": wholeKey(),
		}),
		// A view with no detail to open or no field to type in leaves that key out.
		view("update-look", map[string]recordKey{
			"changed": flagKey(), "scroll_kept": flagKey(), "focus_kept": flagKey(),
			"detail_kept": mayKey(flagKey()), "text_kept": mayKey(flagKey()),
		}),
		{"place-list", true, "", "test", map[string]recordKey{"places": setKey()}},
		{"place-look", true, "page part", "test", map[string]recordKey{
			"page": textKey(), "part": wordKey("tab", "filter", "detail"), "same_after_reload": flagKey(),
			"back": wordKey("closed", "left", "unchanged"),
		}},
		{"search-list", true, "", "test", map[string]recordKey{"searches": setKey()}},
		{"search-look", true, "search", "test", map[string]recordKey{
			"search": textKey(), "without_button": flagKey(), "counted": flagKey(), "count_right": flagKey(),
			"cleared": flagKey(), "same_after_reload": flagKey(),
		}},
		{"region-list", true, "page", "test", map[string]recordKey{
			"page": textKey(), "regions": setKey(), "elements": listKey(),
		}},
		{"region-look", true, "page region state", "test", map[string]recordKey{
			"page": textKey(), "region": textKey(),
			"state": wordKey("ready", "loading", "empty", "error", "stale", "disconnected"),
			"drawn": flagKey(), "shared": flagKey(), "busy": flagKey(), "moved_px": wholeKey(), "wait_said": flagKey(),
			"text": flagKey(), "action": flagKey(), "age": flagKey(), "status": flagKey(),
		}},
		{"field-list", true, "", "test", map[string]recordKey{"fields": setKey()}},
		{"field-dropped", true, "field", "test", map[string]recordKey{
			"field": textKey(), "threw": flagKey(), "drawn": wordKey("dash", "error", "value", "blank"),
		}},
		{"page-list", true, "", "test", map[string]recordKey{"pages": setKey()}},
		{"request-count", true, "page span", "test", map[string]recordKey{
			"page": textKey(), "span": wordKey("load", "journey"), "requests": wholeKey(), "unseen": wholeKey(),
			"refetched_fresh": wholeKey(),
		}},
		{"write-list", true, "", "test", map[string]recordKey{"writes": setKey()}},
		{"write-failed", true, "write", "test", map[string]recordKey{
			"write": textKey(), "drawn_early": flagKey(), "undone": flagKey(),
		}},
		// The browser's own question on an unload is neither the shared part nor a place with an address.
		{"leave-probe", true, "form way", "test", map[string]recordKey{
			"form": textKey(), "way": wordKey("link", "back", "unload"), "asked": flagKey(), "kept": flagKey(),
			"shared": mayKey(flagKey()), "address_safe": mayKey(flagKey()),
		}},
	}
}
