package proof

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// keyKind is the kind of value a key of the record holds.
type keyKind int

const (
	textKind keyKind = iota
	wholeKind
	flagKind
	digestKind
	listKind
	// numberKind is a whole number written as text.
	numberKind
	// dateKind is a day of the calendar in UTC, 2030-01-02.
	dateKind
)

// recordKey is one key of an object of the record: its kind, whether it may be left out, the closed list of its
// words where it has one, where it stands only when another key of the object has one value, which, and how many a
// list holds at most where that is fewer than any list may.
type recordKey struct {
	kind  keyKind
	may   bool
	words []string
	only  *keyValue
	most  int
	form  *valueForm
}

// keyValue is a key and the value it has.
type keyValue struct {
	key   string
	value any
}

func textKey() recordKey   { return recordKey{kind: textKind} }
func wholeKey() recordKey  { return recordKey{kind: wholeKind} }
func flagKey() recordKey   { return recordKey{kind: flagKind} }
func digestKey() recordKey { return recordKey{kind: digestKind} }
func listKey() recordKey   { return recordKey{kind: listKind} }
func dateKey() recordKey   { return recordKey{kind: dateKind} }

func mayKey(f recordKey) recordKey { f.may = true; return f }

func wordKey(words ...string) recordKey { return recordKey{kind: textKind, words: words} }

// withHosted adds host and the keys that say which hosted job it was, which stand only when the host is hosted. A
// job is its check run's number: its shown name can hold a private word.
func withHosted(keys map[string]recordKey) map[string]recordKey {
	keys["host"] = wordKey("hosted", "local")
	for k, f := range map[string]recordKey{
		"workflow": textKey(), "run": wholeKey(), "attempt": wholeKey(), "job": {kind: numberKind},
		"repository": mayKey(textKey()),
	} {
		f.only = &keyValue{"host", "hosted"}
		keys[k] = f
	}
	return keys
}

func lineOneKeys() map[string]recordKey {
	return map[string]recordKey{
		"form": wholeKey(), "items": wholeKey(), "kind": wordKey("gate", "land", "release", "test"), "id": textKey(),
		"commit": textKey(), "began": textKey(), "ended": textKey(), "result": wordKey("pass", "fail", "cancelled"),
	}
}

func whereKeys() map[string]recordKey {
	return withHosted(map[string]recordKey{
		"clean_clone": mayKey(flagKey()), "network_after_deps": mayKey(wordKey("blocked", "open")),
	})
}

// itemRow is one item of the form: its name, how often a record holds it, the one kind of record it stands in where
// the form names one, and its keys. A new item is a row.
type itemRow struct {
	name string
	// once says that a record holds one item of this name, or with per one for each value of that key.
	once bool
	per  string
	only string
	keys map[string]recordKey
}

// itemRows is every item of the form, a closed list.
func itemRows() []itemRow {
	return append([]itemRow{
		{"check", false, "", "", map[string]recordKey{
			"id": textKey(), "tier": wordKey("fast", "land", "full", "release"), "scope": wordKey("whole", "selected"),
			"result": wordKey("pass", "fail", "cancelled", "skipped", "not_applicable"), "inputs": wholeKey(),
			"why":    mayKey(wordKey("reach", "changed", "global", "unplaced")),
			"system": mayKey(wordKey("linux", "darwin", "windows")), "build": mayKey(textKey()),
			"needs": mayKey(wordKey("linux", "darwin", "windows")), "ended": mayKey(momentKey()),
			"browser": mayKey(flagKey()),
		}},
		{"base", true, "", "", map[string]recordKey{"ref": textKey(), "planned": textKey(), "tip": textKey(), "merge_base": mayKey(textKey())}},
		{"plan", true, "", "", map[string]recordKey{"changes": listKey(), "rules": digestKey(), "result": textKey(), "hash": digestKey(), "head": mayKey(textKey())}},
		{"train", true, "", "", map[string]recordKey{
			"members": listKey(), "tree": textKey(), "since_full": mayKey(wholeKey()), "gated_alone": mayKey(listKey()),
		}},
		{"conflict", false, "", "", map[string]recordKey{
			"path": textKey(), "owner": wordKey("generator", "hand"), "by": wordKey("regenerated", "builder", "lander"),
			"rechecked": mayKey(flagKey()),
		}},
		{"review", false, "", "", reviewKeys()},
		{"reaches", false, "", "", map[string]recordKey{"what": textKey(), "named": mayKey(flagKey())}},
		{"protected", false, "", "", map[string]recordKey{"what": filledKey(), "reviewers": mayKey(wholeKey())}},
		{"build", false, "", "", map[string]recordKey{"dir": filledKey(), "digest": digestKey()}},
		{"artifact", false, "", "", map[string]recordKey{
			"name": textKey(), "digest": digestKey(), "tree": mayKey(textKey()), "toolchain": mayKey(textKey()),
			"scanned": mayKey(flagKey()), "dirty": mayKey(flagKey()),
		}},
		{"tag", true, "", "", map[string]recordKey{"name": textKey(), "tree": textKey(), "cites": filledKey()}},
		{"cited", false, "", "", withHosted(map[string]recordKey{
			"id": filledKey(), "tree": textKey(), "result": wordKey("pass", "fail", "cancelled"),
		})},
		{"probe", false, "", "test", map[string]recordKey{
			"from": wordKey("own", "same-site", "other"), "method": methodKey(), "route": routeKey(), "status": wholeKey(),
		}},
		{commandItem, false, "", "test", commandKeys()},
		{"before", true, "", "test", map[string]recordKey{"state": digestKey()}},
		{"first", true, "", "test", map[string]recordKey{"state": digestKey(), "message": textKey(), "taken": wholeKey()}},
		{"second", true, "", "test", map[string]recordKey{"state": digestKey(), "message": textKey(), "taken": wholeKey()}},
		{"selection", true, "", "test", selectionKeys()},
		{"planted", true, "", "test", selectionKeys()},
		{"empty", true, "", "test", map[string]recordKey{"tables": wholeKey()}},
		{"replayed", true, "", "test", map[string]recordKey{"tables": wholeKey()}},
		{"migration", true, "path", "test", map[string]recordKey{"path": textKey(), "file": digestKey()}},
		{"query", true, "query", "test", map[string]recordKey{
			"query": wordKey(model.SchemaQueries()...), "file": digestKey(), "rows": wholeKey(), "planted": wholeKey(),
		}},
		{"contents", true, "", "test", map[string]recordKey{"old": digestKey(), "new": digestKey()}},
		{"crash", true, "after", "test", map[string]recordKey{
			"after": wordKey(crashPoints()...), "target": digestKey(),
		}},
		{"failure", true, "", "test", map[string]recordKey{"made": wholeKey(), "target": digestKey(), "temps": wholeKey()}},
		{"race", true, "", "test", map[string]recordKey{"writers": wholeKey(), "names": wholeKey()}},
		{"open", false, "", "test", map[string]recordKey{
			"needs": wordKey("log", "lock"), "on": wordKey("local", "network", "fuse"), "plain": flagKey(),
			"outcome": wordKey("opened", "refused", "failed"),
		}},
		{"seeded", true, "mutation", "test", map[string]recordKey{"mutation": textKey(), "state": digestKey()}},
		{"fresh", true, "mutation", "test", map[string]recordKey{
			"mutation": textKey(), "outcome": writeOutcome(), "state": digestKey(),
		}},
		{"stale", true, "mutation", "test", map[string]recordKey{
			"mutation": textKey(), "outcome": writeOutcome(), "would": digestKey(), "state": digestKey(),
		}},
		{"missing", true, "mutation", "test", map[string]recordKey{"mutation": textKey(), "outcome": writeOutcome()}},
		{"session", true, "", "test", map[string]recordKey{"lock_timeout": wholeKey(), "statement_timeout": wholeKey()}},
		{"blocked", true, "", "test", map[string]recordKey{"held": flagKey(), "outcome": abortOutcome()}},
		{"retried", true, "", "test", map[string]recordKey{"outcome": abortOutcome()}},
		{"engine", true, "", "test", map[string]recordKey{"engine": textKey(), "version": wholeKey(), "floor": wholeKey()}},
		{"writers", true, "", "test", map[string]recordKey{"sessions": wholeKey(), "wrote": wholeKey(), "found": wholeKey()}},
		{"retry", true, "", "test", map[string]recordKey{"conflicts": wholeKey(), "landed": flagKey()}},
		{"order", true, "", "test", map[string]recordKey{"want": digestKey(), "got": digestKey()}},
		{"time", true, "", "test", map[string]recordKey{"want": digestKey(), "got": digestKey()}},
		// A width is a number written as text: the largest of 64 bits is over what a number of the record may be.
		{"width", true, "", "test", map[string]recordKey{"want": {kind: numberKind}, "got": {kind: numberKind}}},
		{"workload", true, "", "test", map[string]recordKey{"path": textKey(), "file": digestKey(), "operations": wholeKey()}},
		{"kill", false, "", "test", map[string]recordKey{
			"at": wholeKey(), "restarted": flagKey(), "asserted": wholeKey(), "broken": wholeKey(),
		}},
		{"planted-fault", true, "", "test", map[string]recordKey{"broken": wholeKey()}},
		{"source", true, "store", "test", map[string]recordKey{
			"store": textKey(), "minimum": wholeKey(), "before": wholeKey(), "after": wholeKey(),
		}},
		{"restored", true, "store", "test", map[string]recordKey{
			"store": textKey(), "rows": wholeKey(), "integrity": wordKey("ok", "faults", "not-run"),
		}},
	}, slices.Concat(browserItems(), browserMoreItems(), supplyItems(), selectItems(), contractItems(), mustItems(), daemonItems(), serviceItems(), engineItems(), shownItems(), faultItems(), answerItems(), plantedItems(), refusedItems(), liveItems(), landItems(), workItems(), landedItems(), changeItems(), measuredItems(), ownItems(), boundItems(), agentItems(), wordItems(), pageItems())...)
}

// writeOutcome is what a write on a version answered.
func writeOutcome() recordKey { return wordKey("applied", "conflict", "not-found", "other") }

// abortOutcome is how a migration ended, behind a held lock or with the lock let go: one of the engine's own two
// timeouts, applied, still waiting when the run stopped, or anything else.
func abortOutcome() recordKey {
	return wordKey("lock-timeout", "statement-timeout", "applied", "waiting", "other")
}

func selectionKeys() map[string]recordKey {
	return map[string]recordKey{
		"changed": listKey(), "unplaced": listKey(), "chosen": listKey(), "all": listKey(), "reasons": listKey(),
	}
}
