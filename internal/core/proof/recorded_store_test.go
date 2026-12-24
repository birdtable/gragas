package proof_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// storeLines is one good line of each item of the stores' rules, by the item's name.
func storeLines() map[string]string {
	d := `"sha256:` + sum + `"`
	out := map[string]string{}
	for name, keys := range map[string]string{
		"contents": `"old":` + d + `,"new":` + d,
		"crash":    `"after":"renamed","target":` + d,
		"failure":  `"made":1,"target":` + d + `,"temps":0`,
		"race":     `"writers":2,"names":2`,
		"open":     `"needs":"log","on":"fuse","plain":true,"outcome":"refused"`,
		"seeded":   `"mutation":"m","state":` + d,
		"fresh":    `"mutation":"m","outcome":"applied","state":` + d,
		"stale":    `"mutation":"m","outcome":"conflict","would":` + d + `,"state":` + d,
		"missing":  `"mutation":"m","outcome":"not-found"`,
		"session":  `"lock_timeout":4000,"statement_timeout":0`,
		"blocked":  `"held":true,"outcome":"lock-timeout"`,
		"retried":  `"outcome":"applied"`,
		"engine":   `"engine":"e","version":40200,"floor":40200`,
		"writers":  `"sessions":2,"wrote":10,"found":10`,
		"retry":    `"conflicts":1,"landed":true`,
		"order":    `"want":` + d + `,"got":` + d,
		"time":     `"want":` + d + `,"got":` + d,
		"width":    `"want":"18446744073709551615","got":"18446744073709551615"`,
		"workload": `"path":"a.txt","file":` + d + `,"operations":12`,
		"kill":     `"at":3,"restarted":true,"asserted":1,"broken":0`,

		"planted-fault": `"broken":1`,
		"source":        `"store":"s","minimum":1,"before":120,"after":120`,
		"restored":      `"store":"s","rows":120,"integrity":"ok"`,
	} {
		out[name] = `{"item":"` + name + `",` + keys + `}`
	}
	return out
}

func readItems(kind string, lines ...string) error {
	text := strings.Replace(recordOf(len(lines), lines...), `"kind":"gate"`, `"kind":"`+kind+`"`, 1)
	_, err := proof.ReadRecord("r", []byte(text))
	return err
}

// TestARecordedRecordStores reads each item of the stores' rules, once, twice and in a record of another kind.
func TestARecordedRecordStores(t *testing.T) {
	t.Parallel()
	often := map[string]bool{"open": true, "kill": true}
	for name, line := range storeLines() {
		held(t, name, readItems("test", line), "")
		held(t, name+" in a gate record", readItems("gate", line), "line 2: item: stands only in a record of kind test")
		want := "line 3: item: a second item where one may be"
		if often[name] {
			want = ""
		}
		held(t, name+" twice", readItems("test", line, line), want)
	}
}

// TestARecordedRecordStoreValues holds what an item is once for, and the closed words.
func TestARecordedRecordStoreValues(t *testing.T) {
	t.Parallel()
	lines := storeLines()
	for name, c := range map[string]change{
		"crash":  {old: `"renamed"`, new: `"file-flushed"`},
		"seeded": {old: `"m"`, new: `"n"`}, "fresh": {old: `"m"`, new: `"n"`}, "stale": {old: `"m"`, new: `"n"`},
		"missing": {old: `"m"`, new: `"n"`}, "source": {old: `"s"`, new: `"t"`}, "restored": {old: `"s"`, new: `"t"`},
	} {
		c.name = name
		held(t, name+" for two values", readItems("test", lines[name], string(c.of(t, lines[name]))), "")
	}
	for _, c := range []struct{ item, old, new, want string }{
		{"crash", "renamed", "acme", "after: not one of temp-created, file-flushed, renamed, folder-flushed"},
		{"open", "log", "acme", "needs: not one of log, lock"},
		{"open", "fuse", "acme", "on: not one of local, network, fuse"},
		{"open", `"refused"`, `"acme"`, "outcome: not one of opened, refused, failed"},
		{"stale", "conflict", "acme", "outcome: not one of applied, conflict, not-found, other"},
		{"retried", "applied", "acme", "outcome: not one of lock-timeout, statement-timeout, applied, waiting, other"},
		{"restored", `"ok"`, `"acme"`, "integrity: not one of ok, faults, not-run"},
		{"width", `"18446744073709551615",`, `"acme",`, "want: not a number written as text"},
	} {
		line := change{c.item, c.old, c.new, ""}.of(t, lines[c.item])
		held(t, c.item+" "+c.new, readItems("test", string(line)), "line 2: "+c.want)
	}
}
