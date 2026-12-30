package proof

// browserMoreItems is the rest of what a run in a browser writes. No judge reads the two items of the corpus yet:
// their rows let a record that holds them still be read.
func browserMoreItems() []itemRow {
	look := func(name string, counts ...string) itemRow {
		return itemRow{name, false, "", "test", viewKeys(counts...)}
	}
	press := viewKeys("moved_px", "resized_px")
	press["control"] = textKey()
	motion := viewKeys("running", "essential", "long_transitions")
	motion["reduced"] = flagKey()
	return []itemRow{
		look("outline-look", "headings", "skipped"),
		look("status-look", "statuses", "wordless"),
		look("link-look", "links", "unsaid_elsewhere", "here"),
		look("scroll-look", "over_px", "past_box", "bare_scroller", "uncounted_table"),
		look("shift-look", "moved_px", "score_thousandths"),
		look("contrast-look", "passed", "failed", "unsure"),
		look("field-look", "fields", "unlabelled", "wrong_type", "unlinked_hint", "invalid", "no_message",
			"no_summary", "value_lost"),
		look("long-text-look", "slots", "lengthened"),
		look("handler-look", "handlers", "unfocusable", "keyless"),
		{"motion-look", false, "", "test", motion},
		{"motion-plant", true, "", "test", map[string]recordKey{"seen": wholeKey()}},
		{"live-list", true, "", "test", map[string]recordKey{"views": setKey(), "unread": setKey()}},
		{"failed-refresh", true, "view", "test", map[string]recordKey{
			"view": textKey(), "kept": flagKey(), "marked": flagKey(), "age": flagKey(),
		}},
		{"lost-connection", true, "view", "test", map[string]recordKey{
			"view": textKey(), "shown": flagKey(), "time": flagKey(), "status": flagKey(), "blank": flagKey(),
		}},
		{"unread-value", true, "view value", "test", map[string]recordKey{
			"view": textKey(), "value": textKey(), "drawn": wordKey("unknown", "empty", "value"), "reason": flagKey(),
		}},
		{"control-count", false, "", "test", map[string]recordKey{
			"page": textKey(), "state": textKey(), "controls": wholeKey(),
		}},
		{"press-look", false, "", "test", press},
		{"notice-seen", false, "", "test", map[string]recordKey{
			"case": textKey(), "moved_focus": flagKey(), "announced": flagKey(), "left_by_itself": flagKey(),
			"kind": wordKey("status", "error", "action"), "advanced_millis": wholeKey(),
		}},
		{"copy-press", false, "", "test", map[string]recordKey{
			"control": textKey(), "clipboard": wordKey("works", "refused"), "said": wordKey("copied", "failed", "nothing"),
		}},
		{"form-list", true, "", "test", map[string]recordKey{"forms": listKey()}},
		{"refused-submit", false, "", "test", map[string]recordKey{
			"form": textKey(), "invalid": wholeKey(), "focus": wordKey("first-invalid", "summary", "other"),
		}},
		{"action-list", true, "", "test", map[string]recordKey{"actions": listKey()}},
		{"destructive-action", false, "", "test", map[string]recordKey{
			"action": textKey(), "reversible": flagKey(), "asked": flagKey(), "undo": flagKey(),
			"focus": wordKey("safe", "other"),
		}},
		{"overlay-list", true, "", "test", map[string]recordKey{"overlays": listKey()}},
		{"overlay-probe", false, "", "test", map[string]recordKey{
			"overlay": textKey(), "modal": flagKey(), "focus_in": flagKey(), "tab_stayed": flagKey(),
			"escape_closed": flagKey(), "focus_back": flagKey(),
		}},
		{"plant-corpus", true, "", "test", map[string]recordKey{
			"path": textKey(), "file": digestKey(), "plants": wholeKey(),
		}},
		{"corpus-plant", false, "", "test", map[string]recordKey{
			"plant": textKey(), "rule": textKey(), "caught": flagKey(), "instruction": flagKey(),
		}},
	}
}
