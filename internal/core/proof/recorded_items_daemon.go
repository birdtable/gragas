package proof

// daemonItems is what a run writes of a daemon: what it serves, whom it believes, how it comes back from a failed
// replacement, what it sweeps up, what it tells and what it does with a call made twice.
func daemonItems() []itemRow {
	row := func(name, per string, keys map[string]recordKey) itemRow {
		return itemRow{name, per != "", per, "test", keys}
	}
	once := func(name string, keys map[string]recordKey) itemRow { return itemRow{name, true, "", "test", keys} }
	return []itemRow{
		row("route-asked", "route caller", map[string]recordKey{
			"route": textKey(), "caller": textKey(), "served": flagKey(), "listed": flagKey(), "status": wholeKey(),
			"reason": textKey(),
		}),
		row("other-method", "route method", map[string]recordKey{
			"route": textKey(), "method": textKey(), "status": wholeKey(), "allow": mayKey(listKey()),
		}),
		row("get-wrote", "route", map[string]recordKey{"route": textKey(), "wrote": listKey(), "cache": mayKey(textKey())}),
		row("trust-start", "setting given", map[string]recordKey{
			"setting": textKey(), "given": wordKey(trustGiven()...), "listeners": wholeKey(), "believed": wholeKey(),
			"doctor_names": flagKey(),
		}),
		row("failed-replacement", "previous tried", map[string]recordKey{
			"previous": digestKey(), "tried": digestKey(), "running": digestKey(), "window_ms": wholeKey(),
			"took_ms": wholeKey(),
		}),
		once("state-kinds", map[string]recordKey{"kinds": setKey()}),
		row("orphan", "kind id", map[string]recordKey{
			"kind": textKey(), "id": textKey(), "owned": flagKey(), "before": flagKey(), "after": flagKey(),
		}),
		row("provider-asked", "at mine theirs", map[string]recordKey{
			"at": wordKey("setup", "doctor"), "mine": wholeKey(), "theirs": wholeKey(), "drawn": wholeKey(),
			"names": wordKey("reader", "provider", "none"), "deploy_line": flagKey(),
		}),
		row("journal-lines", "stream_set", map[string]recordKey{
			"stream_set": flagKey(), "lines": wholeKey(), "prefixed": wholeKey(),
		}),
		once("notify-setting", map[string]recordKey{"limit": wholeKey(), "new_timers": wholeKey()}),
		// The passes stand in the order they ran, and two may say the same.
		row("notify-pass", "", map[string]recordKey{
			"subject": textKey(), "event": textKey(), "day": dateKey(), "bad": flagKey(), "before": mayKey(textKey()),
			"now": textKey(), "quiet": flagKey(), "sent": wholeKey(),
		}),
		once("keyed-routes", map[string]recordKey{"routes": setKey()}),
		// So do the calls: the first under a key is what the others are held to.
		row("keyed-call", "", map[string]recordKey{
			"route": textKey(), "key": textKey(), "request": digestKey(), "outcome": digestKey(), "state": digestKey(),
			"conflict": flagKey(),
		}),
		row("daemon-met", "daemon command", map[string]recordKey{
			"daemon": textKey(), "command": textKey(), "running": flagKey(), "noticed": wordKey(daemonNoticed()...),
		}),
		row("bus-start", "bus", map[string]recordKey{
			"bus": wordKey("missing", "present"), "pending": wholeKey(), "publishes": wholeKey(),
			"absent_publishes": wholeKey(),
		}),
	}
}

// daemonNoticed is what a command does about the daemon it meets.
func daemonNoticed() []string { return []string{"said", "replaced", "refused", "nothing"} }

// trustGiven is the ways a daemon is started with a trust setting.
func trustGiven() []string { return []string{"missing", "unknown", "set"} }
