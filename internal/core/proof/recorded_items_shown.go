package proof

// shownItems is what a run writes of the rules that no scan of files holds: text from outside shown safely, what a part
// links, a public surface, how long a processing key lives, what an import and a module's suite reach, what a probe
// changes and a backfill that was stopped.
func shownItems() []itemRow {
	row := func(name, per string, keys map[string]recordKey) itemRow {
		return itemRow{name, true, per, "test", keys}
	}
	counts := func(more map[string]recordKey) map[string]recordKey {
		for _, k := range importEffects() {
			more[k] = wholeKey()
		}
		return more
	}
	return []itemRow{
		row("hostile-name", "case", map[string]recordKey{
			"case": textKey(), "marker": textKey(), "input": textKey(), "printed": textKey(), "logged": textKey(),
		}),
		row("subset-build", "part", map[string]recordKey{"part": textKey(), "linked": setKey()}),
		row("whole-build", "", map[string]recordKey{"linked": setKey()}),
		row("surface", "path", map[string]recordKey{"path": textKey(), "digest": digestKey()}),
		row("surface-written", "path", map[string]recordKey{"path": textKey(), "output": textKey()}),
		row("redelivery-path", "consumer path", map[string]recordKey{
			"consumer": textKey(), "path": textKey(), "key_seconds": wholeKey(), "return_seconds": wholeKey(),
		}),
		row("entry-list", "", map[string]recordKey{"entries": setKey(), "loader_told": textKey()}),
		row("entry-import", "entry", counts(map[string]recordKey{"entry": textKey(), "fresh": flagKey(), "loaded": flagKey()})),
		row("planted-import", "", counts(map[string]recordKey{})),
		row("module-list", "", map[string]recordKey{"modules": setKey()}),
		row("sibling-suite", "module", map[string]recordKey{
			"module": textKey(), "declared": setKey(), "blocked": setKey(), "result": wordKey("pass", "fail"),
		}),
		row("sibling-plant", "module", map[string]recordKey{"module": textKey(), "failed": flagKey()}),
		row("probe-kinds", "", map[string]recordKey{"kinds": setKey()}),
		row("probe-state", "kind", map[string]recordKey{"kind": textKey(), "before": textKey(), "after": textKey()}),
		row("planted-probe", "", map[string]recordKey{"refused": flagKey()}),
		row("whole", "", map[string]recordKey{"items": wholeKey(), "before": digestKey(), "digest": digestKey()}),
		row("stopped", "", map[string]recordKey{"done": wholeKey(), "digest": digestKey()}),
		row("resumed", "", map[string]recordKey{"wrote": wholeKey(), "digest": digestKey()}),
		row("again", "", map[string]recordKey{"digest": digestKey()}),
		row("changed-item", "", map[string]recordKey{"digest": digestKey()}),
	}
}

// importEffects is what an import may not do, as the items count it.
func importEffects() []string { return []string{"reads", "sockets", "env", "timers", "children"} }
